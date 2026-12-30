package sip

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/events"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Trunk states.
const (
	TrunkOK          = "ok"          // registered or reachable
	TrunkRegistering = "registering" // registration in progress
	TrunkFailed      = "failed"      // registration rejected or provider unreachable
	TrunkDisabled    = "disabled"    // switched off
	TrunkStatic      = "static"      // without registration (fixed by IP)
)

// trunkContactPrefix is in the registration's Contact. The provider usually sends
// incoming calls to this address; that is how the PBX recognizes the trunk.
const trunkContactPrefix = "tfa-trunk-"

// TrunkStatus is the live state of a trunk.
type TrunkStatus struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	State           string     `json:"state" enum:"ok,registering,failed,disabled,static"`
	Detail          string     `json:"detail,omitempty" doc:"Last response or error message from the provider"`
	LastCode        int        `json:"last_code,omitempty" doc:"Last SIP status code"`
	RegisteredUntil *time.Time `json:"registered_until,omitempty"`
	ActiveCalls     int        `json:"active_calls"`
	Channels        int        `json:"channels" doc:"Maximum calls, 0 = unlimited"`
	Addresses       []string   `json:"addresses" doc:"Provider IP addresses from which incoming calls are accepted"`
	CheckedAt       time.Time  `json:"checked_at"`
}

type trunkRT struct {
	cfg      store.Trunk
	password string
	cancel   context.CancelFunc
	done     chan struct{}
	calls    atomic.Int32
	callID   string

	mu    sync.Mutex
	st    TrunkStatus
	addrs map[string]bool
	cseq  uint32
}

// InitialTrunkState is a trunk's state before the first registration.
func InitialTrunkState(t store.Trunk) string {
	switch {
	case !t.Enabled:
		return TrunkDisabled
	case !t.Register:
		return TrunkStatic
	}
	return TrunkRegistering
}

func (rt *trunkRT) status() TrunkStatus {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	st := rt.st
	st.ActiveCalls = int(rt.calls.Load())
	st.Addresses = make([]string, 0, len(rt.addrs))
	for a := range rt.addrs {
		st.Addresses = append(st.Addresses, a)
	}
	return st
}

func (rt *trunkRT) domain() string {
	if rt.cfg.FromDomain != "" {
		return rt.cfg.FromDomain
	}
	return rt.cfg.Host
}

func (rt *trunkRT) authUser() string {
	if rt.cfg.AuthUsername != "" {
		return rt.cfg.AuthUsername
	}
	return rt.cfg.Username
}

func (rt *trunkRT) transport() string {
	if rt.cfg.Transport == "" {
		return "UDP"
	}
	return strings.ToUpper(rt.cfg.Transport)
}

// target is the provider's host:port.
func (rt *trunkRT) target() string {
	port := rt.cfg.Port
	if port == 0 {
		port = 5060
	}
	return net.JoinHostPort(rt.cfg.Host, strconv.Itoa(port))
}

// usable: the trunk can take another call.
func (rt *trunkRT) usable() bool {
	rt.mu.Lock()
	state := rt.st.State
	rt.mu.Unlock()
	if state != TrunkOK && state != TrunkStatic {
		return false
	}
	return rt.cfg.Channels <= 0 || int(rt.calls.Load()) < rt.cfg.Channels
}

// SetPasswordOpener sets how the PBX decrypts trunk passwords.
func (s *Server) SetPasswordOpener(open func(string) (string, error)) { s.openSecret = open }

// TrunkStatuses returns the state of all trunks.
func (s *Server) TrunkStatuses() map[int64]TrunkStatus {
	s.trunkMu.Lock()
	defer s.trunkMu.Unlock()
	out := make(map[int64]TrunkStatus, len(s.trunks))
	for id, rt := range s.trunks {
		out[id] = rt.status()
	}
	return out
}

// ReloadTrunks re-reads the trunks from the database. Changed trunks
// register again, deleted ones unregister.
func (s *Server) ReloadTrunks(ctx context.Context) error {
	list, err := s.st.ListTrunks(ctx)
	if err != nil {
		return err
	}
	if s.baseCtx == nil {
		return nil // not started yet
	}
	s.trunkMu.Lock()
	defer s.trunkMu.Unlock()
	seen := map[int64]bool{}
	for _, t := range list {
		seen[t.ID] = true
		if old := s.trunks[t.ID]; old != nil {
			if old.cfg.UpdatedAt.Equal(t.UpdatedAt) && strings.Join(old.cfg.Codecs, ",") == strings.Join(t.Codecs, ",") {
				continue
			}
			s.stopTrunkLocked(old)
		}
		s.startTrunkLocked(t)
	}
	for id, rt := range s.trunks {
		if !seen[id] {
			s.stopTrunkLocked(rt)
			delete(s.trunks, id)
		}
	}
	return nil
}

func (s *Server) startTrunkLocked(t store.Trunk) {
	rt := &trunkRT{cfg: t, callID: newID() + newID(), addrs: map[string]bool{}, done: make(chan struct{})}
	rt.st = TrunkStatus{ID: t.ID, Name: t.Name, State: InitialTrunkState(t), Channels: t.Channels, CheckedAt: time.Now().UTC()}
	if t.PasswordEnc != "" && s.openSecret != nil {
		pw, err := s.openSecret(t.PasswordEnc)
		if err != nil {
			s.log.Error("trunk password not readable", "trunk", t.Name, "err", err)
		}
		rt.password = pw
	}
	if old := s.trunks[t.ID]; old != nil {
		// running calls keep counting
		rt.calls.Store(old.calls.Load())
	}
	s.trunks[t.ID] = rt
	ctx, cancel := context.WithCancel(s.baseCtx)
	rt.cancel = cancel
	go func() {
		defer close(rt.done)
		s.trunkLoop(ctx, rt)
	}()
}

func (s *Server) stopTrunkLocked(rt *trunkRT) {
	rt.cancel()
}

func (s *Server) setTrunkState(rt *trunkRT, state, detail string, code int, until *time.Time) {
	rt.mu.Lock()
	changed := rt.st.State != state || rt.st.Detail != detail
	rt.st.State, rt.st.Detail, rt.st.LastCode, rt.st.RegisteredUntil = state, detail, code, until
	rt.st.CheckedAt = time.Now().UTC()
	rt.mu.Unlock()
	if changed {
		s.log.Info("trunk-status", "trunk", rt.cfg.Name, "state", state, "detail", detail, "code", code)
	}
	s.bus.Publish(events.TrunkStatus, rt.status())
}

// resolve remembers the provider's IP addresses.
func (s *Server) resolveHost(ctx context.Context, rt *trunkRT) {
	lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupHost(lctx, rt.cfg.Host)
	if err != nil {
		s.log.Warn("trunk host not resolvable", "trunk", rt.cfg.Name, "host", rt.cfg.Host, "err", err)
		return
	}
	rt.mu.Lock()
	for _, ip := range ips {
		rt.addrs[ip] = true
	}
	rt.mu.Unlock()
}

// trunkLoop keeps the registration alive.
func (s *Server) trunkLoop(ctx context.Context, rt *trunkRT) {
	if !rt.cfg.Enabled {
		s.setTrunkState(rt, TrunkDisabled, "", 0, nil)
		return
	}
	s.resolveHost(ctx, rt)
	if !rt.cfg.Register {
		s.setTrunkState(rt, TrunkStatic, "", 0, nil)
		return
	}
	s.setTrunkState(rt, TrunkRegistering, "", 0, nil)
	backoff := 30 * time.Second
	for {
		expires, code, err := s.registerTrunk(ctx, rt, rt.cfg.RegisterExpiry)
		wait := backoff
		switch {
		case ctx.Err() != nil:
			// unregister (briefly, without waiting for the context)
			uctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _, _ = s.registerTrunk(uctx, rt, 0)
			cancel()
			return
		case err != nil:
			s.setTrunkState(rt, TrunkFailed, err.Error(), code, nil)
			backoff = min(backoff*2, 5*time.Minute)
		default:
			until := time.Now().Add(time.Duration(expires) * time.Second).UTC()
			s.setTrunkState(rt, TrunkOK, "", code, &until)
			backoff = 30 * time.Second
			wait = max(time.Duration(expires)*time.Second*8/10, 20*time.Second)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// ErrTrunkAuth: the provider rejects the credentials.
var ErrTrunkAuth = errors.New("credentials rejected")

// registerTrunk sends a REGISTER (expires 0 = unregister).
func (s *Server) registerTrunk(ctx context.Context, rt *trunkRT, expires int) (int, int, error) {
	if expires != 0 && expires < 60 {
		expires = 600
	}
	domain := rt.domain()
	req := sip.NewRequest(sip.REGISTER, sip.Uri{Scheme: "sip", Host: rt.cfg.Host, Port: rt.cfg.Port})
	req.SetTransport(rt.transport())
	aor := sip.Uri{Scheme: "sip", User: rt.cfg.Username, Host: domain}
	from := &sip.FromHeader{Address: aor, Params: sip.NewParams()}
	from.Params.Add("tag", newID())
	req.AppendHeader(from)
	req.AppendHeader(&sip.ToHeader{Address: aor, Params: sip.NewParams()})
	cid := sip.CallIDHeader(rt.callID)
	req.AppendHeader(&cid)
	rt.mu.Lock()
	rt.cseq++
	seq := rt.cseq
	rt.mu.Unlock()
	req.AppendHeader(&sip.CSeqHeader{SeqNo: seq, MethodName: sip.REGISTER})
	ct := s.trunkContact(rt)
	req.AppendHeader(&ct)
	req.AppendHeader(sip.NewHeader("Expires", strconv.Itoa(expires)))
	req.AppendHeader(sip.NewHeader("Allow", "INVITE, ACK, BYE, CANCEL, OPTIONS"))

	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := s.cli.Do(rctx, req)
	if err == nil && (res.StatusCode == 401 || res.StatusCode == 407) {
		res, err = s.cli.DoDigestAuth(rctx, req, res, sipgo.DigestAuth{Username: rt.authUser(), Password: rt.password})
	}
	if cs := req.CSeq(); cs != nil {
		rt.mu.Lock()
		if cs.SeqNo > rt.cseq {
			rt.cseq = cs.SeqNo
		}
		rt.mu.Unlock()
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return 0, 0, errors.New("no response from provider (timeout)")
		}
		return 0, 0, fmt.Errorf("provider unreachable: %w", err)
	}
	if src := res.Source(); src != "" {
		rt.mu.Lock()
		rt.addrs[security.HostOnly(src)] = true
		rt.mu.Unlock()
	}
	switch {
	case res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 407:
		return 0, res.StatusCode, fmt.Errorf("%w (%d %s)", ErrTrunkAuth, res.StatusCode, res.Reason)
	case res.StatusCode >= 300:
		return 0, res.StatusCode, fmt.Errorf("%d %s", res.StatusCode, res.Reason)
	}
	got := expires
	if h := res.GetHeader("Expires"); h != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(h.Value())); err == nil && v > 0 {
			got = v
		}
	}
	for _, h := range res.GetHeaders("Contact") {
		if c, ok := h.(*sip.ContactHeader); ok && c.Address.User == ct.Address.User {
			if v, ok := c.Params.Get("expires"); ok {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					got = n
				}
			}
		}
	}
	return got, res.StatusCode, nil
}

// trunkContact is our Contact towards the provider.
func (s *Server) trunkContact(rt *trunkRT) sip.ContactHeader {
	ct := s.contactFor(s.trunkRemote(rt), rt.transport())
	ct.Address.User = trunkContactPrefix + strconv.FormatInt(rt.cfg.ID, 10)
	return ct
}

// trunkRemote returns an IP:port of the provider (for choosing the local IP).
func (s *Server) trunkRemote(rt *trunkRT) string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	for a := range rt.addrs {
		return net.JoinHostPort(a, "5060")
	}
	return rt.target()
}

// TestTrunk checks a trunk with OPTIONS (reachability) and, if
// registration is enabled, with a probe registration.
func (s *Server) TestTrunk(ctx context.Context, id int64) (TrunkStatus, error) {
	s.trunkMu.Lock()
	rt := s.trunks[id]
	s.trunkMu.Unlock()
	if rt == nil {
		return TrunkStatus{}, store.ErrNotFound
	}
	if rt.cfg.Register && rt.cfg.Enabled {
		expires, code, err := s.registerTrunk(ctx, rt, rt.cfg.RegisterExpiry)
		if err != nil {
			s.setTrunkState(rt, TrunkFailed, err.Error(), code, nil)
		} else {
			until := time.Now().Add(time.Duration(expires) * time.Second).UTC()
			s.setTrunkState(rt, TrunkOK, "", code, &until)
		}
		return rt.status(), nil
	}
	req := sip.NewRequest(sip.OPTIONS, sip.Uri{Scheme: "sip", Host: rt.cfg.Host, Port: rt.cfg.Port})
	req.SetTransport(rt.transport())
	from := &sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: rt.cfg.Username, Host: rt.domain()}, Params: sip.NewParams()}
	from.Params.Add("tag", newID())
	req.AppendHeader(from)
	req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", Host: rt.domain()}, Params: sip.NewParams()})
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := s.cli.Do(rctx, req)
	st := rt.status()
	if err != nil {
		st.Detail = "provider unreachable: " + err.Error()
		st.LastCode = 0
	} else {
		st.LastCode = res.StatusCode
		st.Detail = fmt.Sprintf("%d %s", res.StatusCode, res.Reason)
	}
	return st, nil
}

// trunkForInbound detects whether an INVITE comes from a trunk. The source IP
// decides; the request URI distinguishes trunks at the same provider.
func (s *Server) trunkForInbound(req *sip.Request) *trunkRT {
	src := req.Source()
	ip := security.HostOnly(src)
	// If the request comes from a registered phone, it is not a trunk.
	s.mu.Lock()
	for _, m := range s.bindings {
		for _, b := range m {
			if b.Source == src {
				s.mu.Unlock()
				return nil
			}
		}
	}
	s.mu.Unlock()
	s.trunkMu.Lock()
	defer s.trunkMu.Unlock()
	var cands []*trunkRT
	for _, rt := range s.trunks {
		if !rt.cfg.Enabled {
			continue
		}
		rt.mu.Lock()
		ok := rt.addrs[ip]
		rt.mu.Unlock()
		if ok {
			cands = append(cands, rt)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	user := req.Recipient.User
	if id, ok := strings.CutPrefix(user, trunkContactPrefix); ok {
		for _, rt := range cands {
			if strconv.FormatInt(rt.cfg.ID, 10) == id {
				return rt
			}
		}
	}
	toUser := ""
	if to := req.To(); to != nil {
		toUser = to.Address.User
	}
	for _, rt := range cands {
		if rt.cfg.Username != "" && (rt.cfg.Username == user || rt.cfg.Username == toUser) {
			return rt
		}
	}
	return cands[0]
}

// trunkInvite calls out via a trunk.
func (s *Server) trunkInvite(ctx context.Context, r *ringer, t externalTarget) ringResult {
	rt, number, cid := t.rt, t.dial, t.cid
	remote := s.trunkRemote(rt)
	offer, err := r.branchOffer(remote, intersect(r.call.allowed, orDefault(rt.cfg.Codecs)))
	if err != nil {
		return ringResult{code: 488, err: err}
	}
	body, _ := offer.Marshal()

	domain := rt.domain()
	if cid == "" {
		cid = rt.cfg.Username
	}
	inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: number, Host: rt.cfg.Host, Port: rt.cfg.Port})
	inv.SetTransport(rt.transport())
	from := &sip.FromHeader{DisplayName: r.from.Name, Address: sip.Uri{Scheme: "sip", User: cid, Host: domain}, Params: sip.NewParams()}
	if t.hide {
		// CLIR (RFC 3323/3325): anonymous From, the real identity only for the provider
		from = &sip.FromHeader{DisplayName: "Anonymous", Address: sip.Uri{Scheme: "sip", User: "anonymous", Host: "anonymous.invalid"}, Params: sip.NewParams()}
	}
	from.Params.Add("tag", newID())
	inv.AppendHeader(from)
	inv.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: domain}, Params: sip.NewParams()})
	inv.AppendHeader(sip.NewHeader("P-Preferred-Identity", "<sip:"+cid+"@"+domain+">"))
	if t.hide {
		inv.AppendHeader(sip.NewHeader("Privacy", "id"))
	}
	inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	inv.AppendHeader(sip.NewHeader("Allow", "INVITE, ACK, BYE, CANCEL, OPTIONS"))
	inv.SetBody(body)

	rt.calls.Add(1)
	fail := func(code int, err error) ringResult {
		rt.calls.Add(-1)
		return ringResult{code: code, err: err}
	}
	ua := &sipgo.DialogUA{Client: s.cli, ContactHDR: s.trunkContact(rt), RewriteContact: true}
	dlg, err := ua.WriteInvite(ctx, inv)
	if err != nil {
		return fail(0, err)
	}
	err = dlg.WaitAnswer(ctx, sipgo.AnswerOptions{
		Username: rt.authUser(), Password: rt.password,
		OnResponse: func(res *sip.Response) error {
			if res.StatusCode == 180 || res.StatusCode == 183 {
				r.onRinging()
			}
			return nil
		}})
	if err != nil {
		code := 0
		var de *sipgo.ErrDialogResponse
		if errors.As(err, &de) {
			code = de.Res.StatusCode
		}
		dlg.Close()
		return fail(code, err)
	}
	l := &leg{client: dlg, trunk: rt, sdp: offer}
	l.set(r.call, r.side)
	s.cliDialogs.Store(dlg.ID, l)
	answer, _ := parseSDP(dlg.InviteResponse.Body())
	return ringResult{leg: l, answer: answer, finish: func() { _ = dlg.Ack(context.Background()) }}
}
