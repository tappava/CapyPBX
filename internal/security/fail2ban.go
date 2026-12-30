// Package security contains the PBX's built-in fail2ban.
//
// Every area (SIP, web UI, API, mailbox PIN) reports failed attempts
// with Fail. Anyone with too many failed attempts in a time window is banned from all
// areas. Every further ban of the same IP lasts twice as long
// (up to the rule's maximum). Networks on the allowlist and loopback
// are never banned.
package security

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

// areas
const (
	ScopeSIP       = "sip"
	ScopeWeb       = "web"
	ScopeAPI       = "api"
	ScopeVoicemail = "voicemail"
)

// Guard is the fail2ban.
type Guard struct {
	st  *store.Store
	bus *events.Bus
	log *slog.Logger
	now func() time.Time

	mu       sync.Mutex
	rules    map[string]store.BanRule
	allow    []netip.Prefix
	banned   map[string]bannedIP // IP -> active ban
	failures map[string][]time.Time
}

type bannedIP struct {
	id        int64
	until     time.Time // zero = permanent
	permanent bool
}

// New loads rules, allowlist and active bans from the database.
func New(ctx context.Context, st *store.Store, bus *events.Bus, log *slog.Logger) (*Guard, error) {
	g := &Guard{st: st, bus: bus, log: log, now: time.Now, failures: map[string][]time.Time{}}
	if err := g.Reload(ctx); err != nil {
		return nil, err
	}
	return g, nil
}

// Reload re-reads rules, allowlist and active bans.
func (g *Guard) Reload(ctx context.Context) error {
	rules, err := g.st.ListBanRules(ctx)
	if err != nil {
		return err
	}
	allow, err := g.st.ListAllow(ctx)
	if err != nil {
		return err
	}
	bans, err := g.st.ActiveBans(ctx)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rules = map[string]store.BanRule{}
	for _, r := range rules {
		g.rules[r.Scope] = r
	}
	g.allow = g.allow[:0]
	for _, a := range allow {
		if p, err := ParseNet(a.CIDR); err == nil {
			g.allow = append(g.allow, p)
		}
	}
	g.banned = map[string]bannedIP{}
	for _, b := range bans {
		bi := bannedIP{id: b.ID, permanent: b.Permanent}
		if b.BannedUntil != nil {
			bi.until = *b.BannedUntil
		}
		g.banned[b.IP] = bi
	}
	return nil
}

// ParseNet understands "192.168.1.0/24", "10.0.0.5" and "::1".
func ParseNet(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		return p.Masked(), err
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// HostOnly turns "1.2.3.4:5060" or "[::1]:80" into the bare IP.
func HostOnly(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

func (g *Guard) allowedLocked(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	if a.IsLoopback() {
		return true
	}
	for _, p := range g.allow {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// IsBanned reports whether an IP is currently banned.
func (g *Guard) IsBanned(ip string) bool {
	ip = HostOnly(ip)
	g.mu.Lock()
	defer g.mu.Unlock()
	b, ok := g.banned[ip]
	if !ok {
		return false
	}
	if b.permanent || g.now().Before(b.until) {
		return true
	}
	delete(g.banned, ip) // expired
	return false
}

// Success resets an IP's counter in an area.
func (g *Guard) Success(scope, ip string) {
	ip = HostOnly(ip)
	g.mu.Lock()
	delete(g.failures, scope+"|"+ip)
	g.mu.Unlock()
}

// Fail reports a failed attempt. Returns true if the IP got banned by it.
func (g *Guard) Fail(ctx context.Context, scope, ip, reason string) bool {
	ip = HostOnly(ip)
	g.mu.Lock()
	rule, ok := g.rules[scope]
	if !ok || !rule.Enabled || g.allowedLocked(ip) {
		g.mu.Unlock()
		return false
	}
	if _, already := g.banned[ip]; already {
		g.mu.Unlock()
		return false
	}
	now := g.now()
	key := scope + "|" + ip
	window := time.Duration(rule.WindowSeconds) * time.Second
	list := g.failures[key][:0:0]
	for _, t := range g.failures[key] {
		if now.Sub(t) < window {
			list = append(list, t)
		}
	}
	list = append(list, now)
	g.failures[key] = list
	if len(list) < rule.MaxAttempts {
		g.mu.Unlock()
		g.log.Debug("failed attempt", "scope", scope, "ip", ip, "reason", reason, "count", len(list))
		return false
	}
	delete(g.failures, key)
	attempts := len(list)
	// Placeholder so that parallel failed attempts do not ban twice.
	g.banned[ip] = bannedIP{until: now.Add(time.Minute)}
	g.mu.Unlock()

	strikes, err := g.st.StrikesFor(ctx, ip)
	if err != nil {
		g.log.Error("read ban history", "err", err)
	}
	strikes++
	dur := BanDuration(rule, strikes)
	until := now.Add(dur)
	b := store.Ban{IP: ip, Scope: scope, Reason: reason, Attempts: attempts, Strikes: strikes, BannedUntil: &until}
	if err := g.st.InsertBan(ctx, &b); err != nil {
		g.log.Error("save ban", "err", err)
	}
	g.mu.Lock()
	g.banned[ip] = bannedIP{id: b.ID, until: until}
	g.mu.Unlock()
	g.log.Warn("ip banned", "ip", ip, "scope", scope, "reason", reason, "attempts", attempts, "strike", strikes, "until", until)
	g.bus.Publish(events.BanCreated, map[string]any{"id": b.ID, "ip": ip, "scope": scope, "reason": reason, "until": until, "strikes": strikes})
	return true
}

// BanDuration computes the ban duration: ban_seconds * 2^(strikes-1), capped.
func BanDuration(r store.BanRule, strikes int) time.Duration {
	d := time.Duration(r.BanSeconds) * time.Second
	max := time.Duration(r.MaxBanSeconds) * time.Second
	for i := 1; i < strikes && d < max; i++ {
		d *= 2
	}
	if max > 0 && d > max {
		d = max
	}
	return d
}

// Unban lifts all bans of an IP.
func (g *Guard) Unban(ctx context.Context, ip, by string) error {
	n, err := g.st.LiftBansForIP(ctx, ip, by)
	if err != nil {
		return err
	}
	g.mu.Lock()
	delete(g.banned, ip)
	for k := range g.failures {
		if strings.HasSuffix(k, "|"+ip) {
			delete(g.failures, k)
		}
	}
	g.mu.Unlock()
	if n > 0 {
		g.log.Info("ban lifted", "ip", ip, "by", by)
		g.bus.Publish(events.BanLifted, map[string]any{"ip": ip, "by": by})
	}
	return nil
}

// BanPermanent makes an existing ban permanent.
func (g *Guard) BanPermanent(ctx context.Context, banID int64) error {
	b, err := g.st.GetBan(ctx, banID)
	if err != nil {
		return err
	}
	if err := g.st.MakeBanPermanent(ctx, banID); err != nil {
		return err
	}
	g.mu.Lock()
	g.banned[b.IP] = bannedIP{id: banID, permanent: true}
	g.mu.Unlock()
	g.bus.Publish(events.BanCreated, map[string]any{"id": banID, "ip": b.IP, "scope": b.Scope, "permanent": true})
	return nil
}

// BanManual bans an IP permanently by hand.
func (g *Guard) BanManual(ctx context.Context, ip, reason string) (store.Ban, error) {
	if _, err := ParseNet(ip); err != nil || strings.Contains(ip, "/") {
		return store.Ban{}, fmt.Errorf("invalid ip %q", ip)
	}
	b := store.Ban{IP: ip, Scope: "manual", Reason: reason, Strikes: 1, Permanent: true}
	if err := g.st.InsertBan(ctx, &b); err != nil {
		return b, err
	}
	g.mu.Lock()
	g.banned[ip] = bannedIP{id: b.ID, permanent: true}
	g.mu.Unlock()
	g.bus.Publish(events.BanCreated, map[string]any{"id": b.ID, "ip": ip, "scope": "manual", "permanent": true})
	return b, nil
}

// Allowed reports whether an IP is on the allowlist.
func (g *Guard) Allowed(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.allowedLocked(HostOnly(ip))
}
