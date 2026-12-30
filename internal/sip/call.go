package sip

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/pion/sdp/v3"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/rtp"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Party is one side of a call.
type Party struct {
	Number string `json:"number"`
	Name   string `json:"name"`
}

// CallInfo is the public view of a call.
type CallInfo struct {
	ID         string     `json:"id"`
	From       Party      `json:"from"`
	To         Party      `json:"to"`
	Via        string     `json:"via,omitempty" doc:"Group or chain the call came through"`
	Direction  string     `json:"direction" enum:"internal,inbound,outbound"`
	Trunk      string     `json:"trunk,omitempty" doc:"Trunk name for external calls"`
	State      string     `json:"state" enum:"ringing,answered" doc:"ringing = ringing, answered = call in progress"`
	Ringing    []string   `json:"ringing,omitempty" doc:"Extensions that are ringing right now"`
	Codec      string     `json:"codec"`
	Local      string     `json:"local,omitempty" enum:"queue,ivr,voicemail,feature,message,park,conference" doc:"The PBX itself is serving the caller right now"`
	StartedAt  time.Time  `json:"started_at"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	Media      *rtp.Stats `json:"media,omitempty"`
	Recording  bool       `json:"recording,omitempty" doc:"The call is being recorded right now"`
}

// Call is a call through the PBX (side A = caller, side B = callee).
// Transfers can swap the dialogs of both sides.
type Call struct {
	ID        string
	SIPCallID string
	StartedAt time.Time
	Direction string

	srv        *Server
	relay      *rtp.Relay
	allowed    []string // codecs side A may receive
	answeredAt atomic.Pointer[time.Time]
	// ctx ends when the call is terminated from outside (API, shutdown) or is over.
	ctx    context.Context
	cancel context.CancelCauseFunc

	mu        sync.Mutex
	From, To  Party
	Via       string
	Codec     string
	fromExt   bool // From is an extension
	toExt     bool
	trunk     *trunkRT // first trunk involved (display, call log)
	legA      *leg
	legB      *leg
	path      []string
	ringer    *ringer                            // while ringing
	lastSDP   map[string]*sdp.SessionDescription // last SDP per side while that side is free during a transfer
	changed   chan struct{}                      // closed when legA/legB change
	ended     bool
	local     string                    // the PBX is serving one side (queue, ivr, voicemail, feature)
	moh       map[string]*media.Session // music on hold per side that put the call on hold
	holdWant  map[string]bool           // latest hold request per side (re-INVITE)
	holdMu    sync.Mutex                // apply hold/unhold one after another
	recording *callRecording            // call recording (nil = none)
}

// leg is one dialog side.
type leg struct {
	mu     sync.Mutex
	call   *Call
	side   string // "a" or "b": which side of the relay
	server *sipgo.DialogServerSession
	client *sipgo.DialogClientSession
	sdp    *sdp.SessionDescription // what the PBX last sent to this side
	ver    sdpState
	trunk  *trunkRT // occupies a channel of this trunk
	closed sync.Once
	ready  chan struct{} // closed once our 200 OK is acknowledged (nil = immediately)
}

func (l *leg) get() (*Call, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.call, l.side
}

func (l *leg) set(c *Call, side string) {
	l.mu.Lock()
	l.call, l.side = c, side
	l.mu.Unlock()
}

func (l *leg) ctx() context.Context {
	if l.server != nil {
		return l.server.Context()
	}
	return l.client.Context()
}

func (l *leg) bye(ctx context.Context) error {
	if l.ready != nil {
		select {
		case <-l.ready:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if l.server != nil {
		return l.server.Bye(ctx)
	}
	return l.client.Bye(ctx)
}

// do sends a request within the dialog.
func (l *leg) do(ctx context.Context, req *sip.Request) (*sip.Response, error) {
	if l.server != nil {
		return l.server.Do(ctx, req)
	}
	return l.client.Do(ctx, req)
}

func (l *leg) write(req *sip.Request) error {
	if l.server != nil {
		return l.server.WriteRequest(req)
	}
	return l.client.WriteRequest(req)
}

// remoteTarget is the contact address of the remote side.
func (l *leg) remoteTarget() sip.Uri {
	if l.server != nil {
		if c := l.server.InviteRequest.Contact(); c != nil {
			return *c.Address.Clone()
		}
		return *l.server.InviteRequest.From().Address.Clone()
	}
	if c := l.client.InviteResponse.Contact(); c != nil {
		return *c.Address.Clone()
	}
	return *l.client.InviteRequest.Recipient.Clone()
}

// callID is the SIP Call-ID of the dialog.
func (l *leg) callID() string {
	if l.server != nil {
		return l.server.InviteRequest.CallID().Value()
	}
	return l.client.InviteRequest.CallID().Value()
}

func (l *leg) source() string {
	if l.server != nil {
		return l.server.InviteRequest.Source()
	}
	if l.client.InviteResponse != nil {
		return l.client.InviteResponse.Source()
	}
	return l.client.InviteRequest.Destination()
}

// close releases the dialog (without BYE).
func (l *leg) close(s *Server) {
	l.closed.Do(func() {
		if l.server != nil {
			s.srvDialogs.Delete(l.server.ID)
			l.server.Close()
		} else {
			s.cliDialogs.Delete(l.client.ID)
			l.client.Close()
		}
		if l.trunk != nil {
			l.trunk.calls.Add(-1)
			s.bus.Publish(events.TrunkStatus, l.trunk.status())
		}
	})
}

// reinvite sends a new offer to this side and waits for the answer.
func (l *leg) reinvite(ctx context.Context, s *Server, offer *sdp.SessionDescription) (*sdp.SessionDescription, error) {
	l.mu.Lock()
	l.ver.stamp(offer)
	l.mu.Unlock()
	body, _ := offer.Marshal()
	req := sip.NewRequest(sip.INVITE, l.remoteTarget())
	req.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	req.SetBody(body)
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := l.do(rctx, req)
	if err != nil {
		return nil, err
	}
	if !res.IsSuccess() {
		return nil, &sipgo.ErrDialogResponse{Res: res}
	}
	ack := sip.NewRequest(sip.ACK, l.remoteTarget())
	ack.AppendHeader(&sip.CSeqHeader{SeqNo: req.CSeq().SeqNo, MethodName: sip.ACK})
	if err := l.write(ack); err != nil {
		s.log.Debug("ack for re-invite", "err", err)
	}
	l.mu.Lock()
	l.sdp = offer
	l.mu.Unlock()
	return parseSDP(res.Body())
}

func (c *Call) answered() bool { return c.answeredAt.Load() != nil }

// Info returns a snapshot.
func (c *Call) Info() CallInfo {
	c.mu.Lock()
	ci := CallInfo{ID: c.ID, From: c.From, To: c.To, Via: c.Via, Direction: c.Direction, State: "ringing", Codec: c.Codec, StartedAt: c.StartedAt}
	if c.trunk != nil {
		ci.Trunk = c.trunk.cfg.Name
	}
	r := c.ringer
	ci.Local = c.local
	cr := c.recording
	c.mu.Unlock()
	if cr != nil {
		ci.Recording = cr.active()
	}
	if r != nil {
		ci.Ringing = r.ringingNumbers()
	}
	if t := c.answeredAt.Load(); t != nil {
		ci.State = "answered"
		ci.AnsweredAt = t
	}
	if c.relay != nil {
		st := c.relay.Stats()
		ci.Media = &st
	}
	return ci
}

// involves reports whether an extension takes part in the call.
func (c *Call) involves(number string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return (c.fromExt && c.From.Number == number) || (c.toExt && c.To.Number == number)
}

// publishStatus publishes the status of the extensions involved.
func (c *Call) publishStatus() {
	c.mu.Lock()
	var nums []string
	if c.fromExt {
		nums = append(nums, c.From.Number)
	}
	if c.toExt {
		nums = append(nums, c.To.Number)
	}
	c.mu.Unlock()
	for _, n := range nums {
		c.srv.PublishStatus(n)
	}
}

// signalLocked wakes up supervise (c.mu must be held).
func (c *Call) signalLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

// slot returns a pointer to legA or legB.
func (c *Call) slot(side string) **leg {
	if side == "a" {
		return &c.legA
	}
	return &c.legB
}

func (c *Call) other(side string) string {
	if side == "a" {
		return "b"
	}
	return "a"
}

// party returns the party of a side (c.mu must be held).
func (c *Call) partyLocked(side string) (Party, bool) {
	if side == "a" {
		return c.From, c.fromExt
	}
	return c.To, c.toExt
}

func (c *Call) setPartyLocked(side string, p Party, isExt bool) {
	if side == "a" {
		c.From, c.fromExt = p, isExt
	} else {
		c.To, c.toExt = p, isExt
	}
}

// Hangup ends the call from outside (API, shutdown).
func (c *Call) Hangup(reason string) {
	c.cancel(errors.New(reason))
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ActiveCalls returns all running calls.
func (s *Server) ActiveCalls() []CallInfo {
	s.mu.Lock()
	calls := make([]*Call, 0, len(s.calls))
	for _, c := range s.calls {
		calls = append(calls, c)
	}
	s.mu.Unlock()
	out := make([]CallInfo, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.Info())
	}
	return out
}

// ErrNoSuchCall: there is no call with this ID.
var ErrNoSuchCall = errors.New("call not found")

// HangupCall ends a call.
func (s *Server) HangupCall(id string) error {
	s.mu.Lock()
	c := s.calls[id]
	s.mu.Unlock()
	if c == nil {
		return ErrNoSuchCall
	}
	c.Hangup("api")
	return nil
}

func respond(req *sip.Request, tx sip.ServerTransaction, code int, reason string) {
	_ = tx.Respond(sip.NewResponseFromRequest(req, code, reason, nil))
}

// onInvite accepts a new call or a re-INVITE.
func (s *Server) onInvite(req *sip.Request, tx sip.ServerTransaction) {
	if to := req.To(); to != nil {
		if _, hasTag := to.Params.Get("tag"); hasTag {
			s.onReInvite(req, tx)
			return
		}
	}
	ctx := context.Background()
	if rt := s.trunkForInbound(req); rt != nil {
		s.onTrunkInvite(ctx, req, tx, rt)
		return
	}
	caller, ok := s.authenticate(ctx, req, tx, "Proxy-Authorization", "Proxy-Authenticate", 407, "Proxy Authentication Required")
	if !ok {
		return
	}
	if from := req.From(); from == nil || from.Address.User != caller.Number {
		s.guard.Fail(ctx, security.ScopeSIP, req.Source(), "invite with another extension's caller number")
		respond(req, tx, 403, "Forbidden")
		return
	}
	target := req.Recipient.User
	from := endpoint{party: Party{Number: caller.Number, Name: caller.Name}, ext: &caller}
	hide := false
	if feat, arg, ok := s.matchFeature(target); ok {
		switch feat {
		case store.FeatGroupPickup, store.FeatDirectedPickup:
			s.onPickup(ctx, req, tx, caller, feat, arg)
			return
		case store.FeatSpeedDial:
			// resolved like a number below
		case store.FeatHideNumberOnce:
			target, hide = arg, true
		default:
			s.runCall(req, tx, from, dest{kind: destFeature, feature: feat, arg: arg, party: Party{Number: target, Name: target}}, "internal")
			return
		}
	}
	d, code := s.resolve(ctx, target, &caller, true)
	if code != 0 {
		s.log.Info("target not reachable", "from", caller.Number, "to", target, "code", code)
		respond(req, tx, code, statusText(code))
		return
	}
	if d.kind == destPark {
		if d.arg == "" || !s.retrievePark(ctx, req, tx, caller, d.arg) {
			respond(req, tx, 404, "Not Found")
		}
		return
	}
	dir := "internal"
	if d.kind == destExternal {
		dir = "outbound"
		if hide {
			d.external.hide = true
		}
	}
	s.runCall(req, tx, from, d, dir)
}

// endpoint is the calling side.
type endpoint struct {
	party Party
	ext   *store.Extension // extension
	trunk *trunkRT         // from outside via this trunk
}

func (e endpoint) codecs() []string {
	if e.ext != nil {
		return orDefault(e.ext.Codecs)
	}
	if e.trunk != nil {
		return orDefault(e.trunk.cfg.Codecs)
	}
	return KnownCodecs
}

// runCall runs a call from start to end.
func (s *Server) runCall(req *sip.Request, tx sip.ServerTransaction, from endpoint, to dest, direction string) {
	log := s.log.With("from", from.party.Number, "to", to.party.Number, "direction", direction, "sip_call_id", req.CallID().Value())

	// check the caller's offer
	offer, err := parseSDP(req.Body())
	if err != nil {
		log.Warn("invite without valid sdp", "err", err)
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	aIP, aPort, err := remoteMedia(offer)
	if err != nil {
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	allowed := from.codecs()
	codec, err := filterCodecs(offer, allowed)
	if err != nil {
		log.Info("no common codec", "allowed", allowed)
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}
	relay, err := rtp.NewRelay(s.alloc, "", s.log.With("call_from", from.party.Number))
	if err != nil {
		log.Error("rtp ports", "err", err)
		respond(req, tx, 503, "Service Unavailable")
		return
	}
	if err := relay.SetRemoteA(aIP, aPort); err != nil {
		relay.Close()
		respond(req, tx, 488, "Not Acceptable Here")
		return
	}

	call := &Call{
		ID: newID(), SIPCallID: req.CallID().Value(),
		From: from.party, To: to.party, Codec: codec,
		StartedAt: time.Now().UTC(), Direction: direction,
		fromExt: from.ext != nil, toExt: to.kind == destExtension,
		srv: s, relay: relay, allowed: allowed, trunk: from.trunk,
		changed:  make(chan struct{}),
		lastSDP:  map[string]*sdp.SessionDescription{},
		moh:      map[string]*media.Session{},
		holdWant: map[string]bool{},
		path:     []string{from.party.Number},
	}
	if to.kind == destGroup || to.kind == destChain {
		call.Via = to.party.Name
	}
	call.ctx, call.cancel = context.WithCancelCause(context.Background())
	defer call.cancel(nil)

	// side A (dialog to the caller)
	uaA := &sipgo.DialogUA{Client: s.cli, ContactHDR: s.contactFor(req.Source(), req.Transport()), RewriteContact: true}
	dlgA, err := uaA.ReadInvite(req, tx)
	if err != nil {
		relay.Close()
		log.Error("dialog a", "err", err)
		respond(req, tx, 500, "Server Internal Error")
		return
	}
	legA := &leg{call: call, side: "a", server: dlgA, trunk: from.trunk, ready: make(chan struct{})}
	if from.trunk != nil {
		from.trunk.calls.Add(1)
	}
	call.legA = legA
	s.srvDialogs.Store(dlgA.ID, legA)
	_ = dlgA.Respond(100, "Trying", nil)

	s.mu.Lock()
	s.calls[call.ID] = call
	s.mu.Unlock()
	log = log.With("call", call.ID)
	log.Info("call started", "codec", codec, "target", to.kind)
	s.bus.Publish(events.CallStarted, call.Info())
	call.publishStatus()

	result := "failed"
	defer func() { s.finishCall(call, result) }()
	defer func() {
		if !call.answered() {
			close(legA.ready)
		}
	}()

	// ringing: work through target, group or chain
	ringCtx, cancelRing := context.WithTimeout(dlgA.Context(), maxRingTime)
	defer cancelRing()
	stop := context.AfterFunc(call.ctx, cancelRing)
	defer stop()
	var ringingOnce sync.Once
	r := s.newRinger(call, offer, call.From, func() {
		ringingOnce.Do(func() { _ = dlgA.Respond(180, "Ringing", nil) })
		s.bus.Publish(events.CallRinging, call.Info())
	})
	call.mu.Lock()
	call.ringer = r
	call.mu.Unlock()
	out := s.ringDest(ringCtx, r, to, 0)
	call.mu.Lock()
	call.ringer = nil
	call.mu.Unlock()
	r.close()

	if out.winner == nil && out.local != nil {
		result = s.answerLocal(call, req, dlgA, legA, offer, *out.local, log)
		return
	}
	if out.winner == nil {
		switch {
		case dlgA.Context().Err() != nil:
			result = "cancelled"
			log.Info("caller hung up before answer")
			return
		case call.ctx.Err() != nil:
			result = "cancelled"
			_ = dlgA.Respond(480, "Temporarily Unavailable", nil)
		case out.reason == outBusy:
			result = "busy"
			_ = dlgA.Respond(486, "Busy Here", nil)
		case out.reason == outRejected:
			result = "rejected"
			_ = dlgA.Respond(603, "Decline", nil)
		case out.reason == outNoAnswer:
			result = "no_answer"
			_ = dlgA.Respond(480, "No Answer", nil)
		case out.code == 404 || out.code == 484 || out.code == 604:
			_ = dlgA.Respond(404, "Not Found", nil)
		default:
			_ = dlgA.Respond(480, "Temporarily Unavailable", nil)
		}
		log.Info("call not established", "result", result, "reason", out.reason, "code", out.code)
		return
	}
	winner := out.winner

	// evaluate the answer of side B
	answer := winner.answer
	err = nil
	if answer == nil {
		err = errNoAudio
	} else if bIP, bPort, e := remoteMedia(answer); e == nil {
		err = relay.SetRemoteB(bIP, bPort)
	} else {
		err = e
	}
	if err == nil {
		if c, e := filterCodecs(answer, call.allowed); e == nil {
			call.mu.Lock()
			call.Codec = c
			call.mu.Unlock()
		} else {
			err = e
		}
	}
	if winner.finish != nil {
		winner.finish()
	}
	call.mu.Lock()
	call.legB = winner.leg
	call.setPartyLocked("b", winner.party, winner.isExt)
	if winner.leg.trunk != nil && call.trunk == nil {
		call.trunk = winner.leg.trunk
	}
	call.path = append(call.path, winner.party.Number)
	call.mu.Unlock()
	if err != nil {
		log.Warn("invalid sdp in answer", "err", err)
		_ = winner.leg.bye(context.Background())
		_ = dlgA.Respond(488, "Not Acceptable Here", nil)
		return
	}
	relay.Start()

	rewriteMedia(answer, s.localIPFor(req.Source()), relay.SockA.Port)
	setDirection(answer, "sendrecv")
	legA.mu.Lock()
	legA.ver.stamp(answer)
	legA.sdp = answer
	legA.mu.Unlock()
	body, _ := answer.Marshal()

	now := time.Now().UTC()
	call.answeredAt.Store(&now)
	result = "answered"
	log.Info("answered", "by", winner.party.Number, "codec", call.Codec)
	s.bus.Publish(events.CallAnswered, call.Info())
	call.publishStatus()

	// 200 OK to the caller; blocks until the ACK.
	go func() {
		defer close(legA.ready)
		if err := dlgA.RespondSDP(body); err != nil {
			log.Warn("no ack from caller", "err", err)
			call.Hangup("no-ack")
		}
	}()
	go func() {
		select {
		case <-legA.ready:
			s.autoRecord(call)
		case <-call.ctx.Done():
		}
	}()
	s.supervise(call, log)
}

// supervise waits until one side hangs up and then ends the other one.
// Transfers may swap the dialogs of both sides on the way.
func (s *Server) supervise(call *Call, log interface {
	Info(string, ...any)
	Debug(string, ...any)
}) {
	never := make(chan struct{})
	var by string
	for by == "" {
		call.mu.Lock()
		a, b, ch := call.legA, call.legB, call.changed
		call.mu.Unlock()
		aDone, bDone := (<-chan struct{})(never), (<-chan struct{})(never)
		if a != nil {
			aDone = a.ctx().Done()
		}
		if b != nil {
			bDone = b.ctx().Done()
		}
		select {
		case <-aDone:
			by = "a"
		case <-bDone:
			by = "b"
		case <-call.ctx.Done():
			by = context.Cause(call.ctx).Error()
		case <-ch:
			continue
		}
		// side replaced in the meantime (transfer)? Keep waiting.
		call.mu.Lock()
		if (by == "a" && call.legA != a) || (by == "b" && call.legB != b) {
			by = ""
		}
		call.mu.Unlock()
	}
	call.mu.Lock()
	call.ended = true
	a, b := call.legA, call.legB
	call.mu.Unlock()
	byeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if a != nil && by != "a" {
		if err := a.bye(byeCtx); err != nil {
			log.Debug("bye to a", "err", err)
		}
	}
	if b != nil && by != "b" {
		if err := b.bye(byeCtx); err != nil {
			log.Debug("bye to b", "err", err)
		}
	}
	log.Info("hung up", "by", by)
}

func orDefault(c []string) []string {
	if len(c) == 0 {
		return KnownCodecs
	}
	return c
}

func cloneSDP(sd *sdp.SessionDescription) *sdp.SessionDescription {
	b, _ := sd.Marshal()
	out, _ := parseSDP(b)
	return out
}

// finishCall cleans up and writes the call log.
func (s *Server) finishCall(call *Call, result string) {
	call.relay.Close()
	call.mu.Lock()
	call.ended = true
	legs := []*leg{call.legA, call.legB}
	moh := call.moh
	call.moh = map[string]*media.Session{}
	call.mu.Unlock()
	for _, m := range moh {
		m.Close()
	}
	for _, l := range legs {
		if l != nil {
			l.close(s)
		}
	}
	s.mu.Lock()
	delete(s.calls, call.ID)
	now := time.Now()
	call.mu.Lock()
	if call.answered() {
		if call.fromExt {
			s.lastCall[call.From.Number] = now
		}
		if call.toExt {
			s.lastCall[call.To.Number] = now
		}
	}
	call.mu.Unlock()
	s.mu.Unlock()

	end := time.Now().UTC()
	call.mu.Lock()
	rec := store.CallRecord{
		CallID: call.ID, Direction: call.Direction,
		FromNumber: call.From.Number, FromName: call.From.Name, ToNumber: call.To.Number, ToName: call.To.Name,
		Codec: call.Codec, Result: result, StartedAt: call.StartedAt, EndedAt: &end,
	}
	path := append([]string{}, call.path...)
	if len(path) == 1 {
		path = append(path, call.To.Number)
	}
	if call.trunk != nil {
		id := call.trunk.cfg.ID
		rec.TrunkID = &id
	}
	call.mu.Unlock()
	rec.Path = joinPath(path)
	rec.Recording = s.finishRecording(call)
	if call.trunk != nil {
		rec.Path += " (" + call.trunk.cfg.Name + ")"
	}
	if t := call.answeredAt.Load(); t != nil {
		rec.AnsweredAt = t
		rec.DurationS = int(end.Sub(*t).Round(time.Second).Seconds())
	}
	if err := s.st.InsertCallRecord(context.Background(), &rec); err != nil {
		s.log.Error("write call record", "err", err)
	}
	info := call.Info()
	s.bus.Publish(events.CallEnded, map[string]any{"call": info, "result": result, "duration_s": rec.DurationS})
	call.publishStatus()
}

func joinPath(p []string) string {
	out := ""
	for i, x := range p {
		if x == "" {
			x = "?"
		}
		if i > 0 {
			out += ">"
		}
		out += x
	}
	return out
}

// findLeg looks up the dialog of a request.
func (s *Server) findLeg(req *sip.Request) *leg {
	if id, err := sip.DialogIDFromRequestUAS(req); err == nil {
		if v, ok := s.srvDialogs.Load(id); ok {
			return v.(*leg)
		}
	}
	if id, err := sip.DialogIDFromRequestUAC(req); err == nil {
		if v, ok := s.cliDialogs.Load(id); ok {
			return v.(*leg)
		}
	}
	return nil
}

// onReInvite answers an INVITE within an existing call
// (e.g. hold on the phone or session refresh). The PBX answers itself
// with its current SDP for this side; the RTP relay keeps running.
func (s *Server) onReInvite(req *sip.Request, tx sip.ServerTransaction) {
	l := s.findLeg(req)
	if l == nil {
		respond(req, tx, 481, "Call/Transaction Does Not Exist")
		return
	}
	c, side := l.get()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sdp == nil {
		respond(req, tx, 491, "Request Pending")
		return
	}
	ans := cloneSDP(l.sdp)
	hold := ""
	if offer, err := parseSDP(req.Body()); err == nil && len(req.Body()) > 0 {
		switch direction(offer) {
		case "sendonly", "inactive":
			hold = "on"
		default:
			hold = "off"
		}
		if ip, port, err := remoteMedia(offer); err == nil {
			if side == "a" {
				_ = c.relay.SetRemoteA(ip, port)
			} else {
				_ = c.relay.SetRemoteB(ip, port)
			}
		}
		setDirection(ans, mirrorDirection(direction(offer)))
	}
	l.ver.stamp(ans)
	body, _ := ans.Marshal()
	res := sip.NewSDPResponseFromRequest(req, body)
	ct := s.contactFor(req.Source(), req.Transport())
	res.AppendHeader(&ct)
	_ = tx.Respond(res)
	s.log.Debug("re-invite answered", "call", c.ID, "side", side, "direction", direction(ans))
	if hold != "" {
		c.mu.Lock()
		c.holdWant[side] = hold == "on"
		c.mu.Unlock()
		go s.applyHold(c, side)
	}
}

func (s *Server) onAck(req *sip.Request, tx sip.ServerTransaction) {
	id, err := sip.DialogIDFromRequestUAS(req)
	if err != nil {
		return
	}
	if v, ok := s.srvDialogs.Load(id); ok {
		if l := v.(*leg); l.server != nil {
			_ = l.server.ReadAck(req, tx)
		}
	}
}

func (s *Server) onBye(req *sip.Request, tx sip.ServerTransaction) {
	if id, err := sip.DialogIDFromRequestUAS(req); err == nil {
		if v, ok := s.srvDialogs.Load(id); ok {
			_ = v.(*leg).server.ReadBye(req, tx)
			return
		}
	}
	if id, err := sip.DialogIDFromRequestUAC(req); err == nil {
		if v, ok := s.cliDialogs.Load(id); ok {
			_ = v.(*leg).client.ReadBye(req, tx)
			return
		}
	}
	respond(req, tx, 481, "Call/Transaction Does Not Exist")
}

func statusText(code int) string {
	switch code {
	case 403:
		return "Forbidden"
	case 404:
		return "Not Found"
	case 482:
		return "Loop Detected"
	case 488:
		return "Not Acceptable Here"
	case 500:
		return "Server Internal Error"
	case 503:
		return "Service Unavailable"
	}
	return "Error"
}
