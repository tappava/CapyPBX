// Package sip is the PBX's SIP core: registrar with digest authentication
// over UDP, TCP and TLS, live status of the extensions and a B2BUA for
// calls with an RTP relay.
//
// The sipgo library handles parsing, transports and transactions.
// This package contains the PBX logic.
package sip

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/config"
	"capypbx/internal/events"
	"capypbx/internal/rtp"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Status of an extension as shown by the web UI and API.
const (
	StatusOffline = "offline"
	StatusIdle    = "idle"    // free
	StatusRinging = "ringing" // ringing
	StatusBusy    = "busy"    // in a call
	StatusDND     = "dnd"     // do not disturb
)

// Limits for the registration duration in seconds.
const (
	minExpires     = 60
	maxExpires     = 3600
	defaultExpires = 3600
	// RingTimeout limits how long an internal call rings.
	RingTimeout = 60 * time.Second
)

// Binding is a phone's registration.
type Binding struct {
	Number       string    `json:"number"`
	Contact      string    `json:"contact" doc:"Contact URI of the phone"`
	Source       string    `json:"source" doc:"Actual source address (IP:port)"`
	Transport    string    `json:"transport" enum:"UDP,TCP,TLS"`
	UserAgent    string    `json:"user_agent"`
	NAT          bool      `json:"nat" doc:"Contact address differs from the source address"`
	RegisteredAt time.Time `json:"registered_at"`
	ExpiresAt    time.Time `json:"expires_at"`

	contact sip.Uri
}

// Server is the SIP core.
type Server struct {
	cfg   config.SIPConfig
	st    *store.Store
	bus   *events.Bus
	guard *security.Guard
	log   *slog.Logger
	alloc *rtp.Allocator

	ua     *sipgo.UserAgent
	srv    *sipgo.Server
	cli    *sipgo.Client
	nonces *nonces

	listenPorts map[string]int // transport -> port
	closers     []func() error

	mu       sync.Mutex
	bindings map[string]map[string]*Binding // number -> contact -> binding
	calls    map[string]*Call
	status   map[string]string

	srvDialogs sync.Map // dialog ID -> *leg
	cliDialogs sync.Map // dialog ID -> *leg

	localIPs sync.Map // target IP -> local IP

	baseCtx    context.Context
	openSecret func(string) (string, error)
	trunkMu    sync.Mutex
	trunks     map[int64]*trunkRT

	defaultLang string // language for external callers
	queueMu     sync.Mutex
	queueWait   map[int64][]*queueEntry // queue -> waiting callers
	ringingIn   map[string]int          // extension -> number of ringing branches
	ringingCall map[string]*Call        // extension -> call in which it rings
	lastCall    map[string]time.Time    // extension -> end of its last call
	rrPos       map[int64]int           // group -> next start position (rotating)

	prov  Provisioner
	subMu sync.Mutex
	subs  map[subKey]*subscription // BLF and MWI subscriptions

	parkMu      sync.Mutex
	parked      map[string]*parkSlot // slot -> parked call
	fc          featureCodeCache
	extChanged  func(ctx context.Context, id int64)
	lastInbound map[string]string // extension -> last outside caller that rang it
	recDir      string            // call recordings ("" = off)
	confMu      sync.Mutex
	confs       map[int64]*conference // active conference rooms
}

// New creates the SIP core (not listening yet).
func New(cfg config.SIPConfig, rtpCfg config.RTPConfig, st *store.Store, bus *events.Bus, guard *security.Guard, log *slog.Logger) (*Server, error) {
	s := &Server{
		cfg: cfg, st: st, bus: bus, guard: guard, log: log,
		alloc:       rtp.NewAllocator(rtpCfg.PortMin, rtpCfg.PortMax),
		nonces:      newNonces(5 * time.Minute),
		bindings:    map[string]map[string]*Binding{},
		calls:       map[string]*Call{},
		status:      map[string]string{},
		listenPorts: map[string]int{},
		trunks:      map[int64]*trunkRT{},
		confs:       map[int64]*conference{},
		ringingIn:   map[string]int{},
		ringingCall: map[string]*Call{},
		lastCall:    map[string]time.Time{},
		rrPos:       map[int64]int{},
		subs:        map[subKey]*subscription{},
		queueWait:   map[int64][]*queueEntry{},
		lastInbound: map[string]string{},
		parked:      map[string]*parkSlot{},
		defaultLang: "de",
	}
	// Banned IPs are dropped even before parsing.
	filter := func(p sip.TransportReadProps, data []byte) ([]byte, error) {
		if p.RemoteAddr != nil && guard.IsBanned(p.RemoteAddr.String()) {
			return nil, nil
		}
		return data, nil
	}
	ua, err := sipgo.NewUA(
		sipgo.WithUserAgent("CapyPBX"),
		sipgo.WithUserAgentTransportLayerOptions(sip.WithTransportLayerReadFilter(filter)),
	)
	if err != nil {
		return nil, err
	}
	s.ua = ua
	if s.srv, err = sipgo.NewServer(ua, sipgo.WithServerLogger(log)); err != nil {
		return nil, err
	}
	if s.cli, err = sipgo.NewClient(ua, sipgo.WithClientLogger(log)); err != nil {
		return nil, err
	}
	s.srv.OnRegister(s.onRegister)
	s.srv.OnInvite(s.onInvite)
	s.srv.OnAck(s.onAck)
	s.srv.OnBye(s.onBye)
	s.srv.OnRefer(s.onRefer)
	s.srv.OnCancel(func(req *sip.Request, tx sip.ServerTransaction) {
		// CANCEL without a matching INVITE transaction
		_ = tx.Respond(sip.NewResponseFromRequest(req, 481, "Call/Transaction Does Not Exist", nil))
	})
	s.srv.OnOptions(func(req *sip.Request, tx sip.ServerTransaction) {
		res := sip.NewResponseFromRequest(req, 200, "OK", nil)
		res.AppendHeader(sip.NewHeader("Allow", "INVITE, ACK, BYE, CANCEL, OPTIONS, REGISTER, REFER, NOTIFY, SUBSCRIBE"))
		_ = tx.Respond(res)
	})
	s.srv.OnSubscribe(s.onSubscribe)
	s.srv.OnNotify(func(req *sip.Request, tx sip.ServerTransaction) {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 200, "OK", nil))
	})
	s.srv.OnNoRoute(func(req *sip.Request, tx sip.ServerTransaction) {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 405, "Method Not Allowed", nil))
	})
	return s, nil
}

// Start listens on all configured transports. Bind errors are
// reported immediately; after that the server runs until ctx ends.
func (s *Server) Start(ctx context.Context, tlsConf *tls.Config) error {
	type l struct{ network, addr string }
	var ls []l
	if s.cfg.Listen != "" {
		ls = append(ls, l{"udp", s.cfg.Listen}, l{"tcp", s.cfg.Listen})
	}
	if s.cfg.TLSListen != "" && tlsConf != nil {
		ls = append(ls, l{"tls", s.cfg.TLSListen})
	}
	for _, x := range ls {
		_, portStr, err := net.SplitHostPort(x.addr)
		if err != nil {
			return fmt.Errorf("sip address %q: %w", x.addr, err)
		}
		port, _ := strconv.Atoi(portStr)
		s.listenPorts[strings.ToUpper(x.network)] = port
		switch x.network {
		case "udp":
			pc, err := net.ListenPacket("udp", x.addr)
			if err != nil {
				return fmt.Errorf("sip udp %s: %w", x.addr, err)
			}
			s.closers = append(s.closers, pc.Close)
			s.joinPnP(pc, x.addr)
			go func() { _ = s.srv.ServeUDP(pc) }()
		case "tcp":
			ln, err := net.Listen("tcp", x.addr)
			if err != nil {
				return fmt.Errorf("sip tcp %s: %w", x.addr, err)
			}
			s.closers = append(s.closers, ln.Close)
			go func() { _ = s.srv.ServeTCP(ln) }()
		case "tls":
			ln, err := tls.Listen("tcp", x.addr, tlsConf)
			if err != nil {
				return fmt.Errorf("sip tls %s: %w", x.addr, err)
			}
			s.closers = append(s.closers, ln.Close)
			go func() { _ = s.srv.ServeTLS(ln) }()
		}
		s.log.Info("sip listening", "transport", x.network, "addr", x.addr)
	}
	s.baseCtx = ctx
	if err := s.ReloadTrunks(ctx); err != nil {
		s.log.Error("load trunks", "err", err)
	}
	go s.sweeper(ctx)
	go func() {
		<-ctx.Done()
		s.shutdown()
	}()
	return nil
}

func (s *Server) shutdown() {
	s.mu.Lock()
	calls := make([]*Call, 0, len(s.calls))
	for _, c := range s.calls {
		calls = append(calls, c)
	}
	s.mu.Unlock()
	for _, c := range calls {
		c.Hangup("shutdown")
	}
	// wait briefly so the BYEs go out
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		n := len(s.calls)
		s.mu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// unregister trunks
	s.trunkMu.Lock()
	rts := make([]*trunkRT, 0, len(s.trunks))
	for _, rt := range s.trunks {
		rts = append(rts, rt)
	}
	s.trunkMu.Unlock()
	for _, rt := range rts {
		select {
		case <-rt.done:
		case <-time.After(3 * time.Second):
		}
	}
	for _, c := range s.closers {
		_ = c()
	}
	s.ua.Close()
}

// sweeper removes expired registrations.
func (s *Server) sweeper(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			var changed []string
			s.mu.Lock()
			for num, m := range s.bindings {
				for k, b := range m {
					if now.After(b.ExpiresAt) {
						delete(m, k)
						changed = append(changed, num)
						s.log.Info("registration expired", "number", num, "contact", b.Contact)
					}
				}
				if len(m) == 0 {
					delete(s.bindings, num)
				}
			}
			s.mu.Unlock()
			s.sweepSubs(now)
			for _, n := range changed {
				s.PublishStatus(n)
			}
		}
	}
}

// --- registrar ---

func (s *Server) onRegister(req *sip.Request, tx sip.ServerTransaction) {
	ctx := context.Background()
	src := req.Source()
	ip := security.HostOnly(src)
	to := req.To()
	if to == nil {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 400, "Bad Request", nil))
		return
	}
	number := to.Address.User

	ext, ok := s.authenticate(ctx, req, tx, "Authorization", "WWW-Authenticate", 401, "Unauthorized")
	if !ok {
		return
	}
	if ext.Number != number {
		// The auth name and the registered number must match.
		s.guard.Fail(ctx, security.ScopeSIP, ip, "register for another number "+number)
		_ = tx.Respond(sip.NewResponseFromRequest(req, 403, "Forbidden", nil))
		return
	}

	contact := req.Contact()
	expires := defaultExpires
	if h := req.GetHeader("Expires"); h != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(h.Value())); err == nil {
			expires = v
		}
	}
	if contact != nil {
		if v, ok := contact.Params.Get("expires"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				expires = n
			}
		}
	}

	switch {
	case contact == nil:
		// Only a query of the current registrations.
	case contact.Address.Wildcard:
		if expires != 0 {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 400, "Bad Request", nil))
			return
		}
		s.mu.Lock()
		delete(s.bindings, number)
		s.mu.Unlock()
		s.log.Info("unregistered", "number", number, "source", src)
	case expires == 0:
		s.mu.Lock()
		if m := s.bindings[number]; m != nil {
			delete(m, contactKey(contact.Address))
			if len(m) == 0 {
				delete(s.bindings, number)
			}
		}
		s.mu.Unlock()
		s.log.Info("unregistered", "number", number, "source", src)
	default:
		if expires < minExpires {
			res := sip.NewResponseFromRequest(req, 423, "Interval Too Brief", nil)
			res.AppendHeader(sip.NewHeader("Min-Expires", strconv.Itoa(minExpires)))
			_ = tx.Respond(res)
			return
		}
		if expires > maxExpires {
			expires = maxExpires
		}
		ua := ""
		if h := req.GetHeader("User-Agent"); h != nil {
			ua = h.Value()
		}
		now := time.Now().UTC()
		b := &Binding{
			Number:       number,
			Contact:      contact.Address.String(),
			Source:       src,
			Transport:    strings.ToUpper(req.Transport()),
			UserAgent:    ua,
			NAT:          isNAT(contact.Address, src),
			RegisteredAt: now,
			ExpiresAt:    now.Add(time.Duration(expires) * time.Second),
			contact:      *contact.Address.Clone(),
		}
		s.mu.Lock()
		m := s.bindings[number]
		if m == nil {
			m = map[string]*Binding{}
			s.bindings[number] = m
		}
		_, existed := m[contactKey(contact.Address)]
		if existed {
			b.RegisteredAt = m[contactKey(contact.Address)].RegisteredAt
		}
		m[contactKey(contact.Address)] = b
		s.mu.Unlock()
		if !existed {
			go s.SendMWI(number)
			s.log.Info("registered", "number", number, "source", src, "transport", b.Transport, "ua", ua, "nat", b.NAT)
		} else {
			s.log.Debug("registration renewed", "number", number, "source", src)
		}
		if err := s.st.TouchDevice(ctx, ext.ID, instanceMAC(contact), ua, b.Transport, ip); err != nil {
			s.log.Error("save device", "err", err)
		}
	}

	res := sip.NewResponseFromRequest(req, 200, "OK", nil)
	s.mu.Lock()
	for _, b := range s.bindings[number] {
		c := &sip.ContactHeader{Address: *b.contact.Clone(), Params: sip.NewParams()}
		c.Params.Add("expires", strconv.Itoa(int(time.Until(b.ExpiresAt).Seconds())))
		res.AppendHeader(c)
	}
	s.mu.Unlock()
	res.AppendHeader(sip.NewHeader("Date", time.Now().UTC().Format(time.RFC1123)))
	_ = tx.Respond(res)
	s.PublishStatus(number)
}

// authenticate checks digest credentials. On failure it responds and
// returns false.
func (s *Server) authenticate(ctx context.Context, req *sip.Request, tx sip.ServerTransaction, authHdr, chalHdr string, chalCode int, chalReason string) (store.Extension, bool) {
	ip := security.HostOnly(req.Source())
	h := req.GetHeader(authHdr)
	sendChallenge := func(stale bool) {
		res := sip.NewResponseFromRequest(req, chalCode, chalReason, nil)
		res.AppendHeader(sip.NewHeader(chalHdr, challenge(s.cfg.Realm, s.nonces.New(ip), stale)))
		_ = tx.Respond(res)
	}
	if h == nil {
		sendChallenge(false)
		return store.Extension{}, false
	}
	cred, err := parseCredentials(h.Value())
	if err != nil {
		s.guard.Fail(ctx, security.ScopeSIP, ip, "broken authorization header")
		_ = tx.Respond(sip.NewResponseFromRequest(req, 400, "Bad Request", nil))
		return store.Extension{}, false
	}
	ok, stale := s.nonces.Check(cred.Nonce, ip)
	if !ok {
		// Expired or foreign nonce: new challenge, not a failed attempt.
		sendChallenge(stale)
		return store.Extension{}, false
	}
	ext, err := s.st.GetExtensionByNumber(ctx, cred.Username)
	if err != nil || !ext.Enabled || !cred.verify(string(req.Method), ext.SIPHA1) {
		reason := "wrong password for " + cred.Username
		if errors.Is(err, store.ErrNotFound) {
			reason = "unknown extension " + cred.Username
		} else if err == nil && !ext.Enabled {
			reason = "extension disabled " + cred.Username
		}
		banned := s.guard.Fail(ctx, security.ScopeSIP, ip, reason)
		s.log.Warn("sip authentication failed", "ip", ip, "user", cred.Username, "method", req.Method, "banned", banned)
		_ = tx.Respond(sip.NewResponseFromRequest(req, 403, "Forbidden", nil))
		return store.Extension{}, false
	}
	s.guard.Success(security.ScopeSIP, ip)
	return ext, true
}

func contactKey(u sip.Uri) string {
	return strings.ToLower(u.Host) + ":" + strconv.Itoa(u.Port) + "/" + u.User
}

// isNAT detects whether the phone is behind NAT: the contact address differs
// from the actual source address.
func isNAT(contact sip.Uri, source string) bool {
	host, port, err := net.SplitHostPort(source)
	if err != nil {
		return false
	}
	p, _ := strconv.Atoi(port)
	cport := contact.Port
	if cport == 0 {
		cport = 5060
	}
	return !strings.EqualFold(contact.Host, host) || (cport != p && p != 0)
}

// Bindings returns the registrations of a number ("" = all).
func (s *Server) Bindings(number string) []Binding {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Binding
	for num, m := range s.bindings {
		if number != "" && num != number {
			continue
		}
		for _, b := range m {
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

// Unregister removes all registrations of a number (e.g. after deleting it).
func (s *Server) Unregister(number string) {
	s.mu.Lock()
	delete(s.bindings, number)
	delete(s.status, number)
	s.mu.Unlock()
}

// --- live status ---

// StatusInfo is the live status of an extension.
type StatusInfo struct {
	Number string    `json:"number"`
	Status string    `json:"status" enum:"offline,idle,ringing,busy,dnd"`
	Call   *CallInfo `json:"call,omitempty" doc:"Current call, if any"`
}

func (s *Server) computeStatus(number string, dnd bool) StatusInfo {
	s.mu.Lock()
	calls := make([]*Call, 0, len(s.calls))
	for _, c := range s.calls {
		calls = append(calls, c)
	}
	ringIn := s.ringingCall[number]
	registered := len(s.bindings[number]) > 0
	s.mu.Unlock()

	si := StatusInfo{Number: number, Status: StatusIdle}
	for _, c := range calls {
		c.mu.Lock()
		isFrom := c.fromExt && c.From.Number == number
		isTo := c.toExt && c.To.Number == number
		c.mu.Unlock()
		if !isFrom && !isTo {
			continue
		}
		info := c.Info()
		si.Call = &info
		switch {
		case c.answered():
			si.Status = StatusBusy
		case isTo:
			si.Status = StatusRinging
		default:
			si.Status = StatusBusy
		}
		return si
	}
	if ringIn != nil {
		info := ringIn.Info()
		si.Call = &info
		si.Status = StatusRinging
		return si
	}
	if !registered {
		si.Status = StatusOffline
		return si
	}
	if dnd {
		si.Status = StatusDND
	}
	return si
}

// Status returns the current status of a number.
func (s *Server) Status(number string, dnd bool) StatusInfo {
	return s.computeStatus(number, dnd)
}

// PublishStatus recomputes the status and sends it when it changes.
func (s *Server) PublishStatus(number string) {
	dnd := false
	if ext, err := s.st.GetExtensionByNumber(context.Background(), number); err == nil {
		dnd = ext.DND
	}
	si := s.computeStatus(number, dnd)
	s.mu.Lock()
	key := si.Status
	if si.Call != nil {
		key += "|" + si.Call.ID + "|" + si.Call.State
	}
	changed := s.status[number] != key
	s.status[number] = key
	s.mu.Unlock()
	if changed {
		s.bus.Publish(events.ExtensionStatus, si)
		s.notifyWatchers(number)
	}
}

// --- helpers ---

// localIPFor returns the local IP through which the PBX reaches remote.
// If an external IP is configured, it is used for all targets outside private networks.
func (s *Server) localIPFor(remote string) string {
	host := security.HostOnly(remote)
	if v, ok := s.localIPs.Load(host); ok {
		return v.(string)
	}
	ip := ""
	if a, err := netip.ParseAddr(host); err == nil && s.cfg.ExternalIP != "" && !a.IsPrivate() && !a.IsLoopback() {
		ip = s.cfg.ExternalIP
	} else if conn, err := net.Dial("udp", net.JoinHostPort(host, "9")); err == nil {
		ip = conn.LocalAddr().(*net.UDPAddr).IP.String()
		conn.Close()
	}
	if ip == "" {
		ip = "127.0.0.1"
	}
	s.localIPs.Store(host, ip)
	return ip
}

// LANAddress returns the address of the PBX in the local network.
func (s *Server) LANAddress() string { return s.localIPFor("192.168.1.1") }

// contactFor builds our Contact header for a peer.
func (s *Server) contactFor(remote, transport string) sip.ContactHeader {
	transport = strings.ToUpper(transport)
	port := s.listenPorts[transport]
	if port == 0 {
		port = s.listenPorts["UDP"]
	}
	u := sip.Uri{Scheme: "sip", User: "capypbx", Host: s.localIPFor(remote), Port: port, UriParams: sip.NewParams()}
	if transport != "UDP" && transport != "" {
		u.UriParams.Add("transport", strings.ToLower(transport))
	}
	return sip.ContactHeader{Address: u}
}
