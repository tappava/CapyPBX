package sip

import (
	"context"
	"encoding/xml"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo/sip"
	"golang.org/x/net/ipv4"

	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Provisioner connects the SIP core with provisioning and the phonebook.
type Provisioner interface {
	PnPEnabled(ctx context.Context) bool
	URL(ctx context.Context, host string) string
	DialString(ctx context.Context, number string) string
	CountryCode(ctx context.Context) string
}

// SetProvisioner sets the provisioning service (plug and play, phonebook).
func (s *Server) SetProvisioner(p Provisioner) { s.prov = p }

// pnpGroup is the multicast address Yealink phones send their plug-and-play
// SUBSCRIBE to when they start without configuration.
var pnpGroup = net.IPv4(224, 0, 1, 75)

// joinPnP lets the UDP socket also receive the plug-and-play multicast.
func (s *Server) joinPnP(pc net.PacketConn, addr string) {
	host, _, _ := net.SplitHostPort(addr)
	if host != "" && host != "0.0.0.0" && host != "::" {
		return // bound to one address: multicast does not arrive there
	}
	p := ipv4.NewPacketConn(pc)
	ifs, err := net.Interfaces()
	if err != nil {
		return
	}
	joined := 0
	for i := range ifs {
		ifi := &ifs[i]
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		if err := p.JoinGroup(ifi, &net.UDPAddr{IP: pnpGroup}); err == nil {
			joined++
		}
	}
	s.log.Debug("plug and play multicast", "group", pnpGroup.String(), "interfaces", joined)
}

// subscription is an accepted SUBSCRIBE dialog (BLF or MWI).
type subscription struct {
	event      string // dialog, message-summary
	number     string // watched extension
	subscriber string // extension that subscribed
	callID     string
	localTag   string // our tag
	remoteTag  string
	localURI   sip.Uri // To of the SUBSCRIBE
	remoteURI  sip.Uri // From of the SUBSCRIBE
	contact    sip.Uri
	source     string
	transport  string
	expires    time.Time

	mu      sync.Mutex
	cseq    uint32
	version int
}

type subKey struct{ callID, remoteTag string }

func eventName(h string) string {
	name, _, _ := strings.Cut(h, ";")
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *Server) onSubscribe(req *sip.Request, tx sip.ServerTransaction) {
	ev := ""
	if h := req.GetHeader("Event"); h != nil {
		ev = h.Value()
	}
	switch eventName(ev) {
	case "ua-profile":
		s.onPnP(req, tx, ev)
	case "dialog", "message-summary":
		s.onWatch(req, tx, eventName(ev))
	default:
		_ = tx.Respond(sip.NewResponseFromRequest(req, 489, "Bad Event", nil))
	}
}

// --- plug and play ---

var reModel = regexp.MustCompile(`(?i)model="?([^";]+)"?`)

// onPnP answers the plug-and-play request of a new phone with the
// provisioning URL (NOTIFY with Content-Type application/url).
func (s *Server) onPnP(req *sip.Request, tx sip.ServerTransaction, ev string) {
	ctx := context.Background()
	src := req.Source()
	ip := security.HostOnly(src)
	if s.prov == nil || !s.prov.PnPEnabled(ctx) || s.guard.IsBanned(ip) {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 489, "Bad Event", nil))
		return
	}
	res := sip.NewResponseFromRequest(req, 200, "OK", nil)
	tag := newID()
	if to := res.To(); to != nil {
		to.Params.Add("tag", tag)
	}
	res.AppendHeader(sip.NewHeader("Expires", "0"))
	_ = tx.Respond(res)

	model := ""
	if m := reModel.FindStringSubmatch(ev); m != nil {
		model = m[1]
	}
	mac := ""
	if f := req.From(); f != nil {
		mac = store.NormalizeMAC(f.Address.User)
	}
	host := s.localIPFor(src)
	url := s.prov.URL(ctx, host)
	s.log.Info("plug and play: provisioning url sent", "mac", mac, "model", model, "ip", ip)
	go func() {
		target := sip.Uri{Scheme: "sip", Host: ip, Port: 5060}
		if c := req.Contact(); c != nil {
			target = *c.Address.Clone()
		}
		n := sip.NewRequest(sip.NOTIFY, target)
		n.SetTransport(req.Transport())
		n.SetDestination(src)
		if to := req.To(); to != nil {
			from := &sip.FromHeader{DisplayName: to.DisplayName, Address: *to.Address.Clone(), Params: sip.NewParams()}
			from.Params.Add("tag", tag)
			n.AppendHeader(from)
		}
		if f := req.From(); f != nil {
			to := &sip.ToHeader{DisplayName: f.DisplayName, Address: *f.Address.Clone(), Params: f.Params.Clone()}
			n.AppendHeader(to)
		}
		if cid := req.CallID(); cid != nil {
			c := sip.CallIDHeader(cid.Value())
			n.AppendHeader(&c)
		}
		n.AppendHeader(&sip.CSeqHeader{SeqNo: 1, MethodName: sip.NOTIFY})
		n.AppendHeader(sip.NewHeader("Event", ev))
		n.AppendHeader(sip.NewHeader("Subscription-State", "terminated;reason=timeout"))
		n.AppendHeader(sip.NewHeader("Content-Type", "application/url"))
		ct := s.contactFor(src, req.Transport())
		n.AppendHeader(&ct)
		n.SetBody([]byte(url))
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if res, err := s.cli.Do(ctx, n); err != nil {
			s.log.Debug("plug and play notify", "ip", ip, "err", err)
		} else {
			s.log.Debug("plug and play notify", "ip", ip, "code", res.StatusCode)
		}
	}()
}

// --- BLF and MWI subscriptions ---

func (s *Server) onWatch(req *sip.Request, tx sip.ServerTransaction, event string) {
	ctx := context.Background()
	expires := 3600
	if h := req.GetHeader("Expires"); h != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(h.Value())); err == nil {
			expires = v
		}
	}
	if expires > 0 && expires < 60 {
		expires = 60
	}
	if expires > 3600 {
		expires = 3600
	}
	cid := ""
	if c := req.CallID(); c != nil {
		cid = c.Value()
	}
	remoteTag := ""
	if f := req.From(); f != nil {
		remoteTag, _ = f.Params.Get("tag")
	}
	key := subKey{cid, remoteTag}

	// refresh or end of an existing subscription
	if to := req.To(); to != nil {
		if _, ok := to.Params.Get("tag"); ok {
			s.subMu.Lock()
			sub := s.subs[key]
			s.subMu.Unlock()
			if sub == nil || security.HostOnly(sub.source) != security.HostOnly(req.Source()) {
				_ = tx.Respond(sip.NewResponseFromRequest(req, 481, "Subscription Does Not Exist", nil))
				return
			}
			s.acceptSub(req, tx, sub, expires)
			return
		}
	}

	ext, ok := s.authenticate(ctx, req, tx, "Authorization", "WWW-Authenticate", 401, "Unauthorized")
	if !ok {
		return
	}
	number := req.Recipient.User
	if event == "message-summary" {
		number = ext.Number
	} else if _, special := s.specialStatus(number); special {
		// parking slot or conference room: the key lights up while in use
	} else if _, err := s.st.GetExtensionByNumber(ctx, number); err != nil {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 404, "Not Found", nil))
		return
	}
	sub := &subscription{event: event, number: number, subscriber: ext.Number, callID: cid, localTag: newID(), remoteTag: remoteTag,
		source: req.Source(), transport: req.Transport()}
	if to := req.To(); to != nil {
		sub.localURI = *to.Address.Clone()
	}
	if f := req.From(); f != nil {
		sub.remoteURI = *f.Address.Clone()
	}
	if c := req.Contact(); c != nil {
		sub.contact = *c.Address.Clone()
	} else {
		sub.contact = sub.remoteURI
	}
	if expires > 0 {
		s.subMu.Lock()
		s.subs[key] = sub
		s.subMu.Unlock()
	}
	s.log.Debug("subscription", "event", event, "number", number, "by", ext.Number, "expires", expires)
	s.acceptSub(req, tx, sub, expires)
}

func (s *Server) acceptSub(req *sip.Request, tx sip.ServerTransaction, sub *subscription, expires int) {
	res := sip.NewResponseFromRequest(req, 200, "OK", nil)
	if to := res.To(); to != nil {
		if _, ok := to.Params.Get("tag"); !ok {
			to.Params.Add("tag", sub.localTag)
		}
	}
	res.AppendHeader(sip.NewHeader("Expires", strconv.Itoa(expires)))
	ct := s.contactFor(sub.source, sub.transport)
	res.AppendHeader(&ct)
	_ = tx.Respond(res)
	sub.mu.Lock()
	sub.expires = time.Now().Add(time.Duration(expires) * time.Second)
	sub.mu.Unlock()
	if expires == 0 {
		s.subMu.Lock()
		delete(s.subs, subKey{sub.callID, sub.remoteTag})
		s.subMu.Unlock()
	}
	go s.notifySub(sub, expires == 0)
}

// subsFor returns the subscriptions for a watched number and event.
func (s *Server) subsFor(number, event string) []*subscription {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	var out []*subscription
	for _, sub := range s.subs {
		if sub.number == number && sub.event == event {
			out = append(out, sub)
		}
	}
	return out
}

// sweepSubs removes expired subscriptions.
func (s *Server) sweepSubs(now time.Time) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for k, sub := range s.subs {
		sub.mu.Lock()
		exp := sub.expires
		sub.mu.Unlock()
		if now.After(exp) {
			delete(s.subs, k)
		}
	}
}

// notifyWatchers sends the new state of an extension to its BLF subscribers.
func (s *Server) notifyWatchers(number string) {
	for _, sub := range s.subsFor(number, "dialog") {
		go s.notifySub(sub, false)
	}
}

// notifySub sends the current state in the subscription dialog.
func (s *Server) notifySub(sub *subscription, terminated bool) {
	host := s.localIPFor(sub.source)
	sub.mu.Lock()
	sub.cseq++
	sub.version++
	cseq, version := sub.cseq, sub.version
	left := int(time.Until(sub.expires).Seconds())
	sub.mu.Unlock()

	var body, ctype string
	switch sub.event {
	case "dialog":
		ctype = "application/dialog-info+xml"
		body = s.dialogInfo(sub.number, host, version)
	case "message-summary":
		ctype = "application/simple-message-summary"
		body = s.mwiBody(sub.number, host)
	}
	state := fmt.Sprintf("active;expires=%d", max(left, 0))
	if terminated {
		state = "terminated;reason=timeout"
	}
	n := sip.NewRequest(sip.NOTIFY, *sub.contact.Clone())
	n.SetTransport(sub.transport)
	n.SetDestination(sub.source)
	from := &sip.FromHeader{Address: *sub.localURI.Clone(), Params: sip.NewParams()}
	from.Params.Add("tag", sub.localTag)
	n.AppendHeader(from)
	to := &sip.ToHeader{Address: *sub.remoteURI.Clone(), Params: sip.NewParams()}
	to.Params.Add("tag", sub.remoteTag)
	n.AppendHeader(to)
	cid := sip.CallIDHeader(sub.callID)
	n.AppendHeader(&cid)
	n.AppendHeader(&sip.CSeqHeader{SeqNo: cseq, MethodName: sip.NOTIFY})
	n.AppendHeader(sip.NewHeader("Event", sub.event))
	n.AppendHeader(sip.NewHeader("Subscription-State", state))
	n.AppendHeader(sip.NewHeader("Content-Type", ctype))
	ct := s.contactFor(sub.source, sub.transport)
	n.AppendHeader(&ct)
	n.SetBody([]byte(body))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := s.cli.Do(ctx, n)
	if err != nil {
		s.log.Debug("notify", "event", sub.event, "number", sub.number, "to", sub.subscriber, "err", err)
		return
	}
	if res.StatusCode == 481 {
		s.subMu.Lock()
		delete(s.subs, subKey{sub.callID, sub.remoteTag})
		s.subMu.Unlock()
	}
}

type dlgIdentity struct {
	Display string `xml:"display,attr,omitempty"`
	URI     string `xml:",chardata"`
}

type dlgTarget struct {
	URI string `xml:"uri,attr"`
}

type dlgParty struct {
	Identity dlgIdentity `xml:"identity"`
	Target   dlgTarget   `xml:"target"`
}

type dlgDialog struct {
	ID        string    `xml:"id,attr"`
	CallID    string    `xml:"call-id,attr,omitempty"`
	Direction string    `xml:"direction,attr,omitempty"`
	State     string    `xml:"state"`
	Local     *dlgParty `xml:"local,omitempty"`
	Remote    *dlgParty `xml:"remote,omitempty"`
}

type dlgInfo struct {
	XMLName xml.Name    `xml:"urn:ietf:params:xml:ns:dialog-info dialog-info"`
	Version int         `xml:"version,attr"`
	State   string      `xml:"state,attr"`
	Entity  string      `xml:"entity,attr"`
	Dialogs []dlgDialog `xml:"dialog"`
}

// dialogInfo builds the RFC 4235 state of an extension: no dialog = idle,
// early = ringing (with the caller, so the key can pick up), confirmed = busy.
func (s *Server) dialogInfo(number, host string, version int) string {
	si, isSlot := s.specialStatus(number)
	if !isSlot {
		dnd := false
		if ext, err := s.st.GetExtensionByNumber(context.Background(), number); err == nil {
			dnd = ext.DND
		}
		si = s.computeStatus(number, dnd)
	}
	uri := func(n string) string { return "sip:" + n + "@" + host }
	info := dlgInfo{Version: version, State: "full", Entity: uri(number)}
	switch si.Status {
	case StatusRinging, StatusBusy, StatusDND:
		d := dlgDialog{ID: "dnd-" + number, State: "confirmed", Direction: "initiator"}
		if si.Call != nil {
			d.ID, d.CallID = si.Call.ID, si.Call.ID
			other := si.Call.To
			if si.Call.To.Number == number {
				other = si.Call.From
				d.Direction = "recipient"
			}
			d.Remote = &dlgParty{Identity: dlgIdentity{Display: other.Name, URI: uri(other.Number)}, Target: dlgTarget{URI: uri(other.Number)}}
			d.Local = &dlgParty{Identity: dlgIdentity{URI: uri(number)}, Target: dlgTarget{URI: uri(number)}}
		}
		if si.Status == StatusRinging {
			d.State = "early"
		}
		info.Dialogs = append(info.Dialogs, d)
	}
	out, _ := xml.MarshalIndent(info, "", " ")
	return xml.Header + string(out)
}

// mwiBody builds the message-summary body of an extension's mailbox.
func (s *Server) mwiBody(number, host string) string {
	ctx := context.Background()
	newMsgs, old := 0, 0
	if ext, err := s.st.GetExtensionByNumber(ctx, number); err == nil {
		if m, err := s.st.GetMailboxByExtension(ctx, ext.ID); err == nil {
			newMsgs, old = m.New, m.Total-m.New
		}
	}
	waiting := "no"
	if newMsgs > 0 {
		waiting = "yes"
	}
	return fmt.Sprintf("Messages-Waiting: %s\r\nMessage-Account: sip:%s@%s\r\nVoice-Message: %d/%d (0/0)\r\n", waiting, number, host, newMsgs, old)
}

// --- check-sync: reload configuration or reboot ---

// CheckSync tells the phones of an extension to download their configuration
// again (reboot = restart afterwards). ip limits it to one phone ("" = all).
// Returns how many phones were reached.
func (s *Server) CheckSync(ctx context.Context, number, ip string, reboot bool) int {
	n := 0
	for _, b := range s.Bindings(number) {
		if ip != "" && security.HostOnly(b.Source) != ip {
			continue
		}
		host := s.localIPFor(b.Source)
		req := sip.NewRequest(sip.NOTIFY, *b.contact.Clone())
		req.SetTransport(b.Transport)
		req.SetDestination(b.Source)
		from := &sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: host}, Params: sip.NewParams()}
		from.Params.Add("tag", newID())
		req.AppendHeader(from)
		req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: host}, Params: sip.NewParams()})
		req.AppendHeader(sip.NewHeader("Event", "check-sync;reboot="+strconv.FormatBool(reboot)))
		req.AppendHeader(sip.NewHeader("Subscription-State", "terminated"))
		ct := s.contactFor(b.Source, b.Transport)
		req.AppendHeader(&ct)
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		res, err := s.cli.Do(c, req)
		cancel()
		if err != nil {
			s.log.Info("check-sync failed", "number", number, "source", b.Source, "err", err)
			continue
		}
		s.log.Info("check-sync sent", "number", number, "source", b.Source, "reboot", reboot, "code", res.StatusCode)
		if res.StatusCode < 300 {
			n++
		}
	}
	return n
}

// --- phonebook ---

// instanceMAC reads the MAC from a +sip.instance like
// "<urn:uuid:00000000-0000-1000-8000-805EC0112233>" (Yealink).
func instanceMAC(c *sip.ContactHeader) string {
	if c == nil {
		return ""
	}
	v, ok := c.Params.Get("+sip.instance")
	if !ok {
		return ""
	}
	v = strings.Trim(v, `"<>`)
	i := strings.LastIndex(v, "-")
	if i < 0 {
		return ""
	}
	return store.NormalizeMAC(v[i+1:])
}
