package sip

import (
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/pion/sdp/v3"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

// onPickup handles call pickup (feature group_pickup, or directed_pickup with
// the extension in arg) and answers the request.
func (s *Server) onPickup(ctx context.Context, req *sip.Request, tx sip.ServerTransaction, picker store.Extension, feature, arg string) bool {
	var cands []string
	target := s.featureCode(feature) + arg
	switch {
	case feature == store.FeatGroupPickup:
		groups, _ := s.st.GroupsOf(ctx, picker.Number)
		seen := map[string]bool{}
		for _, gid := range groups {
			g, err := s.st.GetGroup(ctx, gid)
			if err != nil {
				continue
			}
			for _, m := range g.Members {
				if m != picker.Number && !seen[m] {
					seen[m] = true
					cands = append(cands, m)
				}
			}
		}
	case feature == store.FeatDirectedPickup && arg != "":
		cands = []string{arg}
	default:
		return false
	}
	log := s.log.With("picker", picker.Number, "code", target)

	// find a call ringing at a candidate (oldest first)
	var call *Call
	var victim string
	s.mu.Lock()
	for _, n := range cands {
		if c := s.ringingCall[n]; c != nil && (call == nil || c.StartedAt.Before(call.StartedAt)) {
			call, victim = c, n
		}
	}
	s.mu.Unlock()
	if call == nil {
		log.Info("nothing to pick up")
		respond(req, tx, 404, "Not Found")
		return true
	}
	call.mu.Lock()
	r := call.ringer
	call.mu.Unlock()
	if r == nil {
		respond(req, tx, 404, "Not Found")
		return true
	}

	log.Info("pickup", "call", call.ID, "from", victim)
	s.answerIntoRinger(req, tx, picker, call, r, call.allowed, "pickup:"+picker.Number, log)
	return true
}

// answerIntoRinger answers an extension's INVITE and delivers it as the
// winner of ringer r (call pickup, taking a parked call). It returns when
// the dialog is over.
func (s *Server) answerIntoRinger(req *sip.Request, tx sip.ServerTransaction, picker store.Extension, call *Call, r *ringer, allowed []string, key string, log *slog.Logger) {
	pOffer, err := parseSDP(req.Body())
	if err != nil {
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	codec, err := filterCodecs(pOffer, intersect(allowed, orDefault(picker.Codecs)))
	if err != nil {
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	// answer to the picker: their offer, only this codec, media via the relay
	ans := cloneSDP(pOffer)
	_, _ = filterCodecs(ans, []string{codec})
	rewriteMedia(ans, s.localIPFor(req.Source()), r.port())
	setDirection(ans, "sendrecv")
	// what the other side gets as the answer: its own offer, reduced to the codec
	forA := cloneSDP(r.offer)
	if _, err := filterCodecs(forA, []string{codec}); err != nil {
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	// the picker's media address as the "answer" of its side
	_, pPort, err := remoteMedia(pOffer)
	if err != nil {
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	forA.ConnectionInformation = pOffer.ConnectionInformation
	if m := audioMedia(forA); m != nil {
		m.MediaName.Port.Value = pPort
		m.ConnectionInformation = nil
	}

	ua := &sipgo.DialogUA{Client: s.cli, ContactHDR: s.contactFor(req.Source(), req.Transport()), RewriteContact: true}
	dlg, err := ua.ReadInvite(req, tx)
	if err != nil {
		respond(req, tx, 500, "Server Internal Error")
		return
	}
	l := &leg{server: dlg, ready: make(chan struct{})}
	l.set(call, r.side)
	l.ver.stamp(ans)
	l.sdp = ans
	s.srvDialogs.Store(dlg.ID, l)
	body, _ := ans.Marshal()
	party := Party{Number: picker.Number, Name: picker.Name}
	res := ringResult{key: key, leg: l, answer: forA, party: party, isExt: true,
		finish: func() {
			go func() {
				defer close(l.ready)
				if err := dlg.RespondSDP(body); err != nil {
					log.Warn("no ack", "err", err)
				}
			}()
		}}
	r.mu.Lock()
	r.active++ // subtracted again by wait
	r.mu.Unlock()
	select {
	case r.results <- res:
		// The transaction must stay open until the call is over.
		<-dlg.Context().Done()
	case <-r.done:
		_ = dlg.Respond(481, "Call/Transaction Does Not Exist", nil)
		l.close(s)
	case <-time.After(2 * time.Second):
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
		_ = dlg.Respond(481, "Call/Transaction Does Not Exist", nil)
		l.close(s)
	}
}

// --- transfer (REFER) ---

// onRefer: a phone transfers the call.
// Without Replaces: blind. With Replaces: attended (the consultation call is taken over).
func (s *Server) onRefer(req *sip.Request, tx sip.ServerTransaction) {
	l := s.findLeg(req)
	if l == nil {
		respond(req, tx, 481, "Call/Transaction Does Not Exist")
		return
	}
	call, side := l.get()
	call.mu.Lock()
	_, isExt := call.partyLocked(side)
	current := *call.slot(side) == l
	call.mu.Unlock()
	if !isExt || !current || !call.answered() {
		respond(req, tx, 403, "Forbidden")
		return
	}
	h := req.GetHeader("Refer-To")
	if h == nil {
		respond(req, tx, 400, "Bad Request")
		return
	}
	target, replaces := parseReferTo(h.Value())
	if target == "" && replaces == "" {
		respond(req, tx, 400, "Bad Request")
		return
	}
	respond(req, tx, 202, "Accepted")
	go func() {
		if replaces != "" {
			s.attendedTransfer(call, l, side, replaces)
		} else {
			s.blindTransfer(call, l, side, target)
		}
	}()
}

// parseReferTo splits `<sip:102@host?Replaces=callid%3Bto-tag%3Dx%3Bfrom-tag%3Dy>`.
func parseReferTo(v string) (user, replacesCallID string) {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, "<"); i >= 0 {
		v = v[i+1:]
		if j := strings.Index(v, ">"); j >= 0 {
			v = v[:j]
		}
	}
	uri, hdrs, _ := strings.Cut(v, "?")
	user = uriUser(uri)
	for _, kv := range strings.Split(hdrs, "&") {
		k, val, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "Replaces") {
			if dec, err := url.QueryUnescape(val); err == nil {
				val = dec
			}
			replacesCallID, _, _ = strings.Cut(val, ";")
		}
	}
	return user, replacesCallID
}

// notifyRefer sends the transfer progress to the transferring phone.
func (s *Server) notifyRefer(l *leg, code int, reason string, final bool) {
	req := sip.NewRequest(sip.NOTIFY, l.remoteTarget())
	req.AppendHeader(sip.NewHeader("Event", "refer"))
	state := "active;expires=60"
	if final {
		state = "terminated;reason=noresource"
	}
	req.AppendHeader(sip.NewHeader("Subscription-State", state))
	req.AppendHeader(sip.NewHeader("Content-Type", "message/sipfrag;version=2.0"))
	req.SetBody([]byte("SIP/2.0 " + strconv.Itoa(code) + " " + reason + "\r\n"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := l.do(ctx, req); err != nil {
		s.log.Debug("notify refer", "err", err)
	}
}

// retire hangs up the transferor's old leg (if they do not do it themselves).
func (s *Server) retire(l *leg) {
	select {
	case <-l.ctx().Done():
	case <-time.After(2 * time.Second):
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = l.bye(ctx)
		cancel()
	}
	l.close(s)
}

// blindTransfer: the other party is put through to the target without consultation.
// If nobody answers, the call rings back at the transferor.
func (s *Server) blindTransfer(call *Call, x *leg, side, target string) {
	log := s.log.With("call", call.ID, "target", target)
	call.mu.Lock()
	xParty, _ := call.partyLocked(side)
	if *call.slot(side) != x || call.ended {
		call.mu.Unlock()
		return
	}
	x.mu.Lock()
	call.lastSDP[side] = x.sdp
	x.mu.Unlock()
	*call.slot(side) = nil // the transferor is out, the call continues
	call.signalLocked()
	other, _ := call.partyLocked(call.other(side))
	call.mu.Unlock()
	s.notifyRefer(x, 100, "Trying", false)

	xExt, err := s.st.GetExtensionByNumber(context.Background(), xParty.Number)
	if err != nil {
		call.Hangup("transfer")
		return
	}
	d, code := s.resolve(context.Background(), target, &xExt, true)
	if code != 0 {
		log.Info("transfer: invalid target", "code", code)
		s.notifyRefer(x, code, statusText(code), true)
		// the transferor stays in the call
		call.mu.Lock()
		if *call.slot(side) == nil && !call.ended {
			*call.slot(side) = x
			call.signalLocked()
		}
		call.mu.Unlock()
		return
	}
	if d.kind == destPark {
		d.parkedBy = xParty.Number
	}
	s.notifyRefer(x, 200, "OK", true)
	go s.retire(x)
	// The other party hears hold music while the target rings.
	s.startHold(call, side)
	log.Info("blind transfer", "by", xParty.Number)
	s.bus.Publish(events.CallRinging, call.Info())

	if !s.connectSide(call, side, d, other, log) {
		// call back the transferor
		back := dest{kind: destExtension, party: xParty, ext: &xExt}
		if !s.connectSide(call, side, back, other, log) {
			call.Hangup("transfer-failed")
		}
	}
}

// connectSide rings a target and on answer puts it on the free
// side of the call. If the target is a queue, an IVR menu or
// voicemail, the PBX takes over the side itself.
func (s *Server) connectSide(call *Call, side string, d dest, shown Party, log interface{ Info(string, ...any) }) bool {
	ctx, cancel := context.WithTimeout(call.ctx, 2*time.Minute)
	defer cancel()
	out, ok := s.connectWith(ctx, call, side, shown, log, func(ctx context.Context, r *ringer) outcome {
		return s.ringDest(ctx, r, d, 0)
	})
	if !ok && out.local != nil {
		s.stopHold(call, side) // the PBX serves this side itself now
		go s.runLocal(call, side, *out.local)
		return true
	}
	return ok
}

// connectWith rings via ring and puts the winner on the free
// side. Returns the outcome and whether it connected.
func (s *Server) connectWith(ctx context.Context, call *Call, side string, shown Party, log interface{ Info(string, ...any) }, ring func(context.Context, *ringer) outcome) (outcome, bool) {
	call.mu.Lock()
	base := cloneSDP(call.lastSDPForSide(side))
	codec := call.Codec
	call.mu.Unlock()
	if base == nil {
		return outcome{reason: outFailed}, false
	}
	_, _ = filterCodecs(base, []string{codec})
	r := s.newRinger(call, base, shown, func() {})
	r.side = side
	call.mu.Lock()
	call.ringer = r
	call.mu.Unlock()
	out := ring(ctx, r)
	call.mu.Lock()
	call.ringer = nil
	call.mu.Unlock()
	r.close()
	if out.winner == nil {
		log.Info("target not reached", "reason", out.reason)
		return out, false
	}
	w := out.winner
	if w.finish != nil {
		w.finish()
	}
	if w.answer != nil {
		if ip, port, err := remoteMedia(w.answer); err == nil {
			if side == "a" {
				_ = call.relay.SetRemoteA(ip, port)
			} else {
				_ = call.relay.SetRemoteB(ip, port)
			}
		}
	}
	call.mu.Lock()
	if call.ended || *call.slot(side) != nil {
		call.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = w.leg.bye(ctx)
		cancel()
		w.leg.close(s)
		return out, true
	}
	*call.slot(side) = w.leg
	call.setPartyLocked(side, w.party, w.isExt)
	call.path = append(call.path, w.party.Number)
	if w.leg.trunk != nil && call.trunk == nil {
		call.trunk = w.leg.trunk
	}
	call.signalLocked()
	call.mu.Unlock()
	// stop the PBX's prompts/music on this side: from now on a real call
	call.relay.DetachLocal(side)
	s.stopHold(call, side)
	log.Info("connected", "to", w.party.Number)
	s.bus.Publish(events.CallAnswered, call.Info())
	call.publishStatus()
	go s.autoRecord(call)
	return out, true
}

// lastSDPForSide returns what the PBX last sent to a side
// (points to that side's relay port). c.mu must be held.
func (c *Call) lastSDPForSide(side string) *sdp.SessionDescription {
	if l := *c.slot(side); l != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.sdp
	}
	return c.lastSDP[side]
}

// attendedTransfer: the transferor already has the target in a second
// call (consultation). The target takes their place in the first call.
func (s *Server) attendedTransfer(c1 *Call, x1 *leg, s1, replacesCallID string) {
	log := s.log.With("call", c1.ID)
	// find the consultation call
	var c2 *Call

	var s2 string
	s.mu.Lock()
	for _, c := range s.calls {
		if c == c1 {
			continue
		}
		c.mu.Lock()
		for _, side := range []string{"a", "b"} {
			if l := *c.slot(side); l != nil && l.callID() == replacesCallID {
				c2, s2 = c, side
			}
		}
		c.mu.Unlock()
	}
	s.mu.Unlock()
	if c2 == nil {
		log.Info("transfer: consultation call not found", "replaces", replacesCallID)
		s.notifyRefer(x1, 481, "Call/Transaction Does Not Exist", true)
		return
	}
	o2 := c2.other(s2)
	if !c2.answered() {
		// target still ringing: end the consultation and transfer blind
		c2.mu.Lock()
		target, _ := c2.partyLocked(o2)
		c2.mu.Unlock()
		c2.Hangup("transferred")
		s.blindTransfer(c1, x1, s1, target.Number)
		return
	}
	c2.mu.Lock()
	n := *c2.slot(o2)
	nParty, nExt := c2.partyLocked(o2)
	c2.mu.Unlock()
	if n == nil {
		s.notifyRefer(x1, 481, "Call/Transaction Does Not Exist", true)
		return
	}
	s.notifyRefer(x1, 100, "Trying", false)

	// the target gets the relay port of the transferor's side in call 1 via re-INVITE
	c1.mu.Lock()
	offer := cloneSDP(c1.lastSDPForSide(s1))
	codec := c1.Codec
	c1.mu.Unlock()
	if offer == nil {
		s.notifyRefer(x1, 500, "Server Internal Error", true)
		return
	}
	_, _ = filterCodecs(offer, []string{codec})
	setDirection(offer, "sendrecv")
	ans, err := n.reinvite(context.Background(), s, offer)
	if err != nil {
		log.Info("transfer: target rejects new sdp", "err", err)
		s.notifyRefer(x1, 488, "Not Acceptable Here", true)
		return
	}
	if ip, port, err := remoteMedia(ans); err == nil {
		if s1 == "a" {
			_ = c1.relay.SetRemoteA(ip, port)
		} else {
			_ = c1.relay.SetRemoteB(ip, port)
		}
	}
	// detach the target from call 2 and put it into call 1
	c2.mu.Lock()
	if *c2.slot(o2) == n {
		*c2.slot(o2) = nil
		c2.signalLocked()
	}
	c2.mu.Unlock()
	c1.mu.Lock()
	if c1.ended || *c1.slot(s1) != x1 {
		c1.mu.Unlock()
		s.notifyRefer(x1, 487, "Request Terminated", true)
		c2.Hangup("transfer-failed")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = n.bye(ctx)
		cancel()
		n.close(s)
		return
	}
	n.set(c1, s1)
	*c1.slot(s1) = n
	c1.setPartyLocked(s1, nParty, nExt)
	c1.path = append(c1.path, nParty.Number)
	if n.trunk != nil && c1.trunk == nil {
		c1.trunk = n.trunk
	}
	c1.signalLocked()
	c1.mu.Unlock()

	s.notifyRefer(x1, 200, "OK", true)
	log.Info("attended transfer done", "to", nParty.Number)
	c2.Hangup("transferred")
	go s.retire(x1)
	s.bus.Publish(events.CallAnswered, c1.Info())
	c1.publishStatus()
}
