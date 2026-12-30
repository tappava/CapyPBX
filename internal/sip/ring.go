package sip

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/pion/sdp/v3"

	"capypbx/internal/store"
)

// maxRingTime limits the total ringing of a call (chains with many steps).
const maxRingTime = 10 * time.Minute

// Kinds of call targets.
const (
	destExtension = "extension"
	destGroup     = "group"
	destChain     = "chain"
	destExternal  = "external"
	// targets where the PBX answers itself:
	destQueue      = "queue"
	destIVR        = "ivr"
	destVoicemail  = "voicemail"
	destFeature    = "feature" // feature codes (*97, *98, *45 …)
	destMessage    = "message" // play a system prompt (arg) and hang up
	destPark       = "park"    // park the call (arg = slot, "" = first free)
	destConference = "conference"
)

// isLocal reports whether the PBX answers itself for this target.
func (d dest) isLocal() bool {
	switch d.kind {
	case destQueue, destIVR, destVoicemail, destFeature, destMessage, destPark, destConference:
		return true
	}
	return false
}

// dest is a resolved call target.
type dest struct {
	kind     string
	party    Party // display (number and name of the target)
	ext      *store.Extension
	group    *store.Group
	chain    *store.Chain
	external *externalTarget
	queue    *store.Queue
	ivr      *store.IVR
	mailbox  *store.Mailbox
	feature  string // feature code, e.g. "*97"
	arg      string // argument of the feature code
	direct   bool   // directly dialed extension: forwarding applies
	parkedBy string // park: extension that parked the call
	conf     *store.ConferenceRoom
}

// externalTarget is an outside number via a trunk.
type externalTarget struct {
	rt   *trunkRT
	dial string // number in the provider's format
	cid  string // outbound caller number
	hide bool   // withhold the caller number (CLIR)
}

// resolve turns a dialed number into a target. perms = the extension
// whose dialing permissions apply to external targets (nil = no check).
// Returns a SIP status code on errors.
func (s *Server) resolve(ctx context.Context, number string, perms *store.Extension, direct bool) (dest, int) {
	if feat, arg, ok := s.matchFeature(number); s.prov != nil && ok && feat == store.FeatSpeedDial {
		// speed dial *0<nn> from the phonebook
		c, err := s.st.GetContactBySpeedDial(ctx, arg)
		if err != nil {
			return dest{}, 404
		}
		for _, n := range []string{c.Phone, c.Mobile, c.Other} {
			if n == "" {
				continue
			}
			d, code := s.resolve(ctx, s.prov.DialString(ctx, n), perms, direct)
			if code == 0 && d.party.Name == "" {
				d.party.Name = c.Name
			}
			return d, code
		}
		return dest{}, 404
	}
	if d, ok := s.parkDest(ctx, number); ok {
		return d, 0
	}
	if d, ok := s.conferenceDest(ctx, number); ok {
		return d, 0
	}
	if ext, err := s.st.GetExtensionByNumber(ctx, number); err == nil {
		if !ext.Enabled {
			return dest{}, 404
		}
		if perms != nil && perms.Number != ext.Number {
			if p, err := s.st.GetPermissions(ctx, perms.ID); err == nil && !p.Internal {
				return dest{}, 403
			}
		}
		return dest{kind: destExtension, party: Party{Number: ext.Number, Name: ext.Name}, ext: &ext, direct: direct}, 0
	}
	if g, err := s.st.GetGroupByNumber(ctx, number); err == nil {
		return s.timeRouted(ctx, dest{kind: destGroup, party: Party{Number: g.Number, Name: g.Name}, group: &g})
	}
	if c, err := s.st.GetChainByNumber(ctx, number); err == nil {
		return s.timeRouted(ctx, dest{kind: destChain, party: Party{Number: c.Number, Name: c.Name}, chain: &c})
	}
	if q, err := s.st.GetQueueByNumber(ctx, number); err == nil {
		return dest{kind: destQueue, party: Party{Number: q.Number, Name: q.Name}, queue: &q}, 0
	}
	if v, err := s.st.GetIVRByNumber(ctx, number); err == nil {
		return dest{kind: destIVR, party: Party{Number: v.Number, Name: v.Name}, ivr: &v}, 0
	}
	if m, err := s.st.GetMailboxByNumber(ctx, number); err == nil && m.ExtensionID == nil {
		return dest{kind: destVoicemail, party: Party{Number: m.Number, Name: m.Name}, mailbox: &m}, 0
	}
	t, code := s.routeExternal(ctx, number, perms)
	if code != 0 {
		return dest{}, code
	}
	return dest{kind: destExternal, party: Party{Number: t.display}, external: &t.externalTarget}, 0
}

// resolveTarget resolves a target by kind (inbound routes, chain steps).
func (s *Server) resolveTarget(ctx context.Context, kind, target string) (dest, int) {
	switch kind {
	case destGroup:
		id, _ := strconv.ParseInt(target, 10, 64)
		g, err := s.st.GetGroup(ctx, id)
		if err != nil {
			return dest{}, 404
		}
		return s.timeRouted(ctx, dest{kind: destGroup, party: Party{Number: g.Number, Name: g.Name}, group: &g})
	case destChain:
		id, _ := strconv.ParseInt(target, 10, 64)
		c, err := s.st.GetChain(ctx, id)
		if err != nil {
			return dest{}, 404
		}
		return s.timeRouted(ctx, dest{kind: destChain, party: Party{Number: c.Number, Name: c.Name}, chain: &c})
	case destExternal:
		return s.resolve(ctx, target, nil, false)
	case destQueue:
		id, _ := strconv.ParseInt(target, 10, 64)
		q, err := s.st.GetQueue(ctx, id)
		if err != nil {
			return dest{}, 404
		}
		return dest{kind: destQueue, party: Party{Number: q.Number, Name: q.Name}, queue: &q}, 0
	case destIVR:
		id, _ := strconv.ParseInt(target, 10, 64)
		v, err := s.st.GetIVR(ctx, id)
		if err != nil {
			return dest{}, 404
		}
		return dest{kind: destIVR, party: Party{Number: v.Number, Name: v.Name}, ivr: &v}, 0
	case destVoicemail:
		id, _ := strconv.ParseInt(target, 10, 64)
		m, err := s.st.GetMailbox(ctx, id)
		if err != nil {
			return dest{}, 404
		}
		name := m.Name
		if name == "" {
			name = m.Number
		}
		return dest{kind: destVoicemail, party: Party{Number: m.Number, Name: name}, mailbox: &m}, 0
	}
	ext, err := s.st.GetExtensionByNumber(ctx, target)
	if err != nil || !ext.Enabled {
		return dest{}, 404
	}
	return dest{kind: destExtension, party: Party{Number: ext.Number, Name: ext.Name}, ext: &ext, direct: true}, 0
}

// --- ringer ---

// ringResult is the result of a ringing branch (an extension with
// all its phones, or an external target).
type ringResult struct {
	key    string
	leg    *leg
	answer *sdp.SessionDescription
	finish func() // ACK to the B side
	party  Party
	isExt  bool
	code   int
	err    error
}

type branch struct {
	cancel   context.CancelFunc
	done     chan struct{}
	answered bool
}

// ringer rings any number of targets for a call. The first target
// that answers wins.
type ringer struct {
	s         *Server
	call      *Call
	offer     *sdp.SessionDescription // the other party's offer (codecs filtered)
	from      Party                   // display shown to the callee
	side      string                  // relay side for the target ("b"; also "a" when transferring)
	onRinging func()

	results chan ringResult
	done    chan struct{}
	wake    chan struct{}

	mu       sync.Mutex
	gen      context.Context // ends on cancelAll
	genStop  context.CancelFunc
	branches map[string]*branch
	active   int // started branches without result
	hunters  int // running round-robin sequences
	closed   bool
	codes    []int
}

func (s *Server) newRinger(call *Call, offer *sdp.SessionDescription, from Party, onRinging func()) *ringer {
	r := &ringer{s: s, call: call, offer: offer, from: from, side: "b", onRinging: onRinging,
		results: make(chan ringResult), done: make(chan struct{}), wake: make(chan struct{}, 1), branches: map[string]*branch{}}
	r.gen, r.genStop = context.WithCancel(context.Background())
	return r
}

func (r *ringer) port() int {
	if r.side == "a" {
		return r.call.relay.SockA.Port
	}
	return r.call.relay.SockB.Port
}

func (r *ringer) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// ringingNumbers returns the extensions currently ringing.
func (r *ringer) ringingNumbers() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for k, b := range r.branches {
		select {
		case <-b.done:
		default:
			if n, ok := extKey(k); ok {
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func extKey(k string) (string, bool) {
	if len(k) > 4 && k[:4] == "ext:" {
		return k[4:], true
	}
	return "", false
}

// isRinging reports whether an extension is currently ringing in this ringer.
func (r *ringer) isRinging(number string) bool {
	return slices.Contains(r.ringingNumbers(), number)
}

// start starts a branch. fn runs in its own goroutine.
func (r *ringer) start(key string, fn func(ctx context.Context) ringResult) *branch {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	if b := r.branches[key]; b != nil {
		select {
		case <-b.done:
		default:
			r.mu.Unlock()
			return nil // already ringing: no duplicate calls
		}
	}
	ctx, cancel := context.WithCancel(r.gen)
	b := &branch{cancel: cancel, done: make(chan struct{})}
	r.branches[key] = b
	r.active++
	r.mu.Unlock()
	if n, ok := extKey(key); ok {
		r.s.setRinging(n, r.call, true)
	}
	go func() {
		res := fn(ctx)
		res.key = key
		if res.leg != nil {
			r.mu.Lock()
			b.answered = true
			r.mu.Unlock()
		}
		close(b.done)
		if n, ok := extKey(key); ok {
			r.s.setRinging(n, r.call, false)
		}
		r.deliver(res)
	}()
	return b
}

func (r *ringer) deliver(res ringResult) {
	select {
	case r.results <- res:
	case <-r.done:
		r.discard(res)
	}
}

// discard hangs up a phone that answered too late.
func (r *ringer) discard(res ringResult) {
	if res.leg == nil {
		return
	}
	if res.finish != nil {
		res.finish()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = res.leg.bye(ctx)
	res.leg.close(r.s)
}

// cancelAll ends all ringing branches and running sequences.
func (r *ringer) cancelAll() {
	r.mu.Lock()
	r.genStop()
	r.gen, r.genStop = context.WithCancel(context.Background())
	r.mu.Unlock()
}

func (r *ringer) close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.genStop()
	r.mu.Unlock()
	close(r.done)
}

// Results of wait.
const (
	waitTimeout   = "timeout"
	waitExhausted = "exhausted"
	waitCancelled = "cancelled"
)

// wait waits up to d for an answer. Without an answer: waitTimeout when
// the time is up, waitExhausted when no branch is ringing any more.
func (r *ringer) wait(ctx context.Context, d time.Duration) (*ringResult, string) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		r.mu.Lock()
		idle := r.active == 0 && r.hunters == 0
		r.mu.Unlock()
		if idle {
			return nil, waitExhausted
		}
		select {
		case res := <-r.results:
			r.mu.Lock()
			r.active--
			r.mu.Unlock()
			if res.leg != nil {
				r.cancelAll() // all others stop ringing
				return &res, ""
			}
			if res.code != 0 {
				r.mu.Lock()
				r.codes = append(r.codes, res.code)
				r.mu.Unlock()
			}
		case <-r.wake:
		case <-timer.C:
			return nil, waitTimeout
		case <-ctx.Done():
			return nil, waitCancelled
		}
	}
}

// lastCodes returns the codes of the branches that failed since the last call.
func (r *ringer) lastCodes() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.codes
	r.codes = nil
	return c
}

// branchOffer builds the offer for a target: the other party's codecs ∩ allowed.
func (r *ringer) branchOffer(remote string, allowed []string) (*sdp.SessionDescription, error) {
	o := cloneSDP(r.offer)
	if o == nil {
		return nil, errNoAudio
	}
	if _, err := filterCodecs(o, allowed); err != nil {
		return nil, err
	}
	rewriteMedia(o, r.s.localIPFor(remote), r.port())
	setDirection(o, "sendrecv")
	return o, nil
}

// ringExt rings all phones of an extension.
func (r *ringer) ringExt(ext store.Extension) *branch {
	bindings := r.s.Bindings(ext.Number)
	if len(bindings) == 0 {
		return nil
	}
	party := Party{Number: ext.Number, Name: ext.Name}
	if r.call.Direction == "inbound" {
		r.s.noteInbound(ext.Number, r.from.Number)
	}
	return r.start("ext:"+ext.Number, func(ctx context.Context) ringResult {
		res := r.s.forkInvite(ctx, r, bindings, orDefault(ext.Codecs))
		res.party, res.isExt = party, true
		return res
	})
}

// ringExternal dials an outside number.
func (r *ringer) ringExternal(t externalTarget, party Party) *branch {
	return r.start("ext-out:"+t.dial, func(ctx context.Context) ringResult {
		if !t.rt.usable() {
			return ringResult{code: 503, err: errors.New("trunk not available")}
		}
		res := r.s.trunkInvite(ctx, r, t)
		res.party = party
		return res
	})
}

// --- extension state ---

// Reasons why a target did not answer.
const (
	outAnswered = "answered"
	outBusy     = "busy"
	outOffline  = "offline"
	outNoAnswer = "no_answer"
	outRejected = "rejected"
	outFailed   = "failed"
)

type outcome struct {
	winner *ringResult
	reason string
	code   int
	local  *dest // the PBX answers itself (queue, IVR, voicemail)
}

// extState reports whether an extension can be rung right now.
func (s *Server) extState(ext store.Extension, self *Call) string {
	if !ext.Enabled {
		return outOffline
	}
	s.mu.Lock()
	registered := len(s.bindings[ext.Number]) > 0
	ringing := s.ringingIn[ext.Number] > 0
	s.mu.Unlock()
	if !registered {
		return outOffline
	}
	if ext.DND {
		return outBusy
	}
	if ringing {
		return outBusy
	}
	s.mu.Lock()
	calls := make([]*Call, 0, len(s.calls))
	for _, c := range s.calls {
		calls = append(calls, c)
	}
	s.mu.Unlock()
	for _, c := range calls {
		if c != self && c.involves(ext.Number) {
			return outBusy
		}
	}
	return ""
}

func (s *Server) setRinging(number string, c *Call, on bool) {
	s.mu.Lock()
	if on {
		s.ringingIn[number]++
		s.ringingCall[number] = c
	} else {
		s.ringingIn[number]--
		if s.ringingIn[number] <= 0 {
			delete(s.ringingIn, number)
			delete(s.ringingCall, number)
		}
	}
	s.mu.Unlock()
	s.PublishStatus(number)
}

// --- flow ---

// ringDest rings a target, including forwarding, groups and chains.
func (s *Server) ringDest(ctx context.Context, r *ringer, d dest, depth int) outcome {
	if depth > 5 {
		s.log.Warn("forwarding loop", "target", d.party.Number)
		return outcome{reason: outFailed, code: 482}
	}
	if d.isLocal() {
		r.cancelAll()
		return outcome{reason: outAnswered, local: &d}
	}
	switch d.kind {
	case destExtension:
		return s.ringExtension(ctx, r, *d.ext, d.direct, depth)
	case destGroup:
		started := s.ringGroup(ctx, r, *d.group)
		if started == 0 {
			return outcome{reason: outBusy}
		}
		res, why := r.wait(ctx, groupDuration(*d.group))
		return s.outcomeOf(r, res, why)
	case destChain:
		return s.ringChain(ctx, r, *d.chain)
	case destExternal:
		if r.ringExternal(*d.external, d.party) == nil {
			return outcome{reason: outFailed}
		}
		res, why := r.wait(ctx, 3*RingTimeout)
		return s.outcomeOf(r, res, why)
	}
	return outcome{reason: outFailed}
}

func (s *Server) outcomeOf(r *ringer, res *ringResult, why string) outcome {
	if res != nil {
		return outcome{winner: res, reason: outAnswered}
	}
	codes := r.lastCodes()
	switch why {
	case waitTimeout:
		return outcome{reason: outNoAnswer}
	case waitCancelled:
		return outcome{reason: outFailed}
	}
	o := outcome{reason: outNoAnswer}
	for _, c := range codes {
		switch c {
		case 486, 600:
			o.reason, o.code = outBusy, c
		case 603:
			if o.reason != outBusy {
				o.reason, o.code = outRejected, c
			}
		default:
			if o.code == 0 && c != 487 {
				o.code = c
				if c == 404 || c == 484 || c == 503 {
					o.reason = outFailed
				}
			}
		}
	}
	return o
}

// ringExtension: an extension with its forwarding.
func (s *Server) ringExtension(ctx context.Context, r *ringer, ext store.Extension, direct bool, depth int) outcome {
	f := ext.Forward
	follow := func(target string) outcome {
		d, code := s.resolve(ctx, target, &ext, true)
		if code != 0 {
			s.log.Warn("invalid forwarding target", "ext", ext.Number, "target", target, "code", code)
			return outcome{reason: outFailed, code: code}
		}
		s.log.Info("forwarding", "ext", ext.Number, "target", target)
		r.call.mu.Lock()
		r.call.path = append(r.call.path, ext.Number)
		r.call.mu.Unlock()
		return s.ringDest(ctx, r, d, depth+1)
	}
	if direct && f.Always != "" {
		return follow(f.Always)
	}
	// the extension's voicemail (applies when no forwarding matches)
	var vm *dest
	if direct {
		if m, err := s.st.GetMailboxByExtension(ctx, ext.ID); err == nil && m.Enabled {
			vm = &dest{kind: destVoicemail, party: Party{Number: ext.Number, Name: ext.Name}, mailbox: &m}
		}
	}
	toVoicemail := func(o outcome) outcome {
		if vm == nil {
			return o
		}
		r.cancelAll()
		s.log.Info("voicemail", "ext", ext.Number, "reason", o.reason)
		return outcome{reason: outAnswered, local: vm}
	}
	state := s.extState(ext, r.call)
	if state != "" {
		if direct && state == outOffline && f.Offline != "" {
			return follow(f.Offline)
		}
		if direct && state == outBusy && f.Busy != "" {
			return follow(f.Busy)
		}
		return toVoicemail(outcome{reason: state})
	}
	timeout := RingTimeout
	if direct && (f.NoAnswer != "" || vm != nil) {
		secs := f.NoAnswerSeconds
		if secs <= 0 {
			secs = 20
		}
		timeout = time.Duration(secs) * time.Second
	}
	if r.ringExt(ext) == nil {
		return toVoicemail(outcome{reason: outBusy})
	}
	res, why := r.wait(ctx, timeout)
	o := s.outcomeOf(r, res, why)
	if !direct || o.winner != nil || ctx.Err() != nil {
		return o
	}
	switch {
	case o.reason == outNoAnswer && f.NoAnswer != "":
		r.cancelAll()
		return follow(f.NoAnswer)
	case (o.reason == outBusy || o.reason == outRejected) && f.Busy != "":
		r.cancelAll()
		return follow(f.Busy)
	}
	return toVoicemail(o)
}

func groupDuration(g store.Group) time.Duration {
	if g.Strategy == store.StrategySimultaneous || g.Strategy == "" {
		return RingTimeout
	}
	n := max(len(g.Members), 1)
	return time.Duration(n*max(g.RingSeconds, 1)+2) * time.Second
}

// orderMembers sorts the members by the group's strategy.
func (s *Server) orderMembers(g store.Group) []string {
	m := append([]string{}, g.Members...)
	switch g.Strategy {
	case store.StrategyLongestIdle:
		s.mu.Lock()
		last := make(map[string]time.Time, len(m))
		for _, n := range m {
			last[n] = s.lastCall[n]
		}
		s.mu.Unlock()
		sort.SliceStable(m, func(i, j int) bool { return last[m[i]].Before(last[m[j]]) })
	case store.StrategyRoundRobin:
		if len(m) > 0 {
			s.mu.Lock()
			start := s.rrPos[g.ID] % len(m)
			s.rrPos[g.ID] = start + 1
			s.mu.Unlock()
			m = append(m[start:], m[:start]...)
		}
	}
	return m
}

// ringGroup starts ringing a group. Returns the number of members
// ringing (for round robin: the members that are free).
func (s *Server) ringGroup(ctx context.Context, r *ringer, g store.Group) int {
	members := s.orderMembers(g)
	var free []store.Extension
	for _, n := range members {
		ext, err := s.st.GetExtensionByNumber(ctx, n)
		if err != nil || r.isRinging(n) {
			continue
		}
		if s.extState(ext, r.call) != "" {
			continue // busy or away: skip
		}
		free = append(free, ext)
	}
	if len(free) == 0 {
		return 0
	}
	if g.Strategy == store.StrategySimultaneous || g.Strategy == "" {
		n := 0
		for _, ext := range free {
			if r.ringExt(ext) != nil {
				n++
			}
		}
		return n
	}
	// round robin: each member for ring_seconds
	per := time.Duration(max(g.RingSeconds, 1)) * time.Second
	r.mu.Lock()
	r.hunters++
	hctx := r.gen
	r.mu.Unlock()
	go func() {
		defer func() {
			r.mu.Lock()
			r.hunters--
			r.mu.Unlock()
			r.poke()
		}()
		for _, ext := range free {
			if hctx.Err() != nil {
				return
			}
			if s.extState(ext, r.call) != "" {
				continue
			}
			b := r.ringExt(ext)
			r.poke()
			if b == nil {
				continue
			}
			select {
			case <-b.done:
			case <-time.After(per):
				b.cancel()
				<-b.done
			case <-hctx.Done():
				return
			}
			r.mu.Lock()
			won := b.answered
			r.mu.Unlock()
			if won {
				return
			}
		}
	}()
	return len(free)
}

// ringChain works through the steps of a ring chain.
func (s *Server) ringChain(ctx context.Context, r *ringer, c store.Chain) outcome {
	last := outcome{reason: outNoAnswer}
	for i, st := range c.Steps {
		if ctx.Err() != nil {
			return outcome{reason: outFailed}
		}
		if !st.ContinueRinging {
			r.cancelAll()
		}
		started := 0
		switch st.TargetType {
		case destQueue, destIVR, destVoicemail:
			// The chain ends here: the PBX answers.
			r.cancelAll()
			if d, code := s.resolveTarget(ctx, st.TargetType, st.Target); code == 0 {
				return outcome{reason: outAnswered, local: &d}
			}
			s.log.Warn("chain step: target missing", "chain", c.Name, "type", st.TargetType, "target", st.Target)
			continue
		case destExtension:
			if ext, err := s.st.GetExtensionByNumber(ctx, st.Target); err == nil && !r.isRinging(ext.Number) && s.extState(ext, r.call) == "" {
				if r.ringExt(ext) != nil {
					started = 1
				}
			}
		case destGroup:
			if id, err := strconv.ParseInt(st.Target, 10, 64); err == nil {
				if g, err := s.st.GetGroup(ctx, id); err == nil {
					started = s.ringGroup(ctx, r, g)
				}
			}
		case destExternal:
			if t, code := s.routeExternal(ctx, st.Target, nil); code == 0 {
				if r.ringExternal(t.externalTarget, Party{Number: t.display}) != nil {
					started = 1
				}
			}
		}
		s.log.Debug("chain step", "chain", c.Name, "step", i+1, "target", st.Target, "started", started)
		if started == 0 && !st.ContinueRinging {
			continue // nobody free: move on immediately
		}
		secs := time.Duration(max(st.Seconds, 1)) * time.Second
		res, why := r.wait(ctx, secs)
		o := s.outcomeOf(r, res, why)
		if o.winner != nil {
			return o
		}
		if why == waitCancelled {
			return outcome{reason: outFailed}
		}
		last = o
	}
	r.cancelAll()
	return last
}

// forkInvite rings all phones of an extension at once. The
// first phone to answer wins; the others get CANCEL (or BYE
// if they answered at the same time).
func (s *Server) forkInvite(ctx context.Context, r *ringer, bindings []Binding, codecs []string) ringResult {
	type result struct {
		leg  *leg
		res  *sip.Response
		code int
		err  error
	}
	results := make(chan result, len(bindings))
	cancels := make([]context.CancelFunc, len(bindings))
	call := r.call

	started := 0
	for i, b := range bindings {
		legCtx, cancel := context.WithCancel(ctx)
		cancels[i] = cancel
		offer, err := r.branchOffer(b.Source, intersect(call.allowed, codecs))
		if err != nil {
			results <- result{code: 488, err: err}
			continue
		}
		started++
		body, _ := offer.Marshal()

		inv := sip.NewRequest(sip.INVITE, *b.contact.Clone())
		inv.SetTransport(b.Transport)
		inv.SetDestination(b.Source)
		localIP := s.localIPFor(b.Source)
		from := &sip.FromHeader{DisplayName: r.from.Name, Address: sip.Uri{Scheme: "sip", User: r.from.Number, Host: localIP}, Params: sip.NewParams()}
		from.Params.Add("tag", newID())
		to := &sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: b.Number, Host: localIP}, Params: sip.NewParams()}
		inv.AppendHeader(from)
		inv.AppendHeader(to)
		inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		inv.AppendHeader(sip.NewHeader("Allow", "INVITE, ACK, BYE, CANCEL, OPTIONS, REFER, NOTIFY"))
		if call.Via != "" {
			inv.AppendHeader(sip.NewHeader("Alert-Info", "<http://127.0.0.1/group>;info=group"))
		}
		inv.SetBody(body)

		ua := &sipgo.DialogUA{Client: s.cli, ContactHDR: s.contactFor(b.Source, b.Transport), RewriteContact: true}
		go func() {
			dlg, err := ua.WriteInvite(legCtx, inv)
			if err != nil {
				results <- result{err: err}
				return
			}
			err = dlg.WaitAnswer(legCtx, sipgo.AnswerOptions{OnResponse: func(res *sip.Response) error {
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
				results <- result{code: code, err: err}
				return
			}
			l := &leg{side: r.side, client: dlg}
			l.set(call, r.side)
			l.sdp = offer
			s.cliDialogs.Store(dlg.ID, l)
			results <- result{leg: l, res: dlg.InviteResponse}
		}()
	}

	var winner *leg
	var winRes *sip.Response
	finalCode := 0
	var lastErr error
	for range bindings {
		x := <-results
		switch {
		case x.leg != nil && winner == nil:
			winner, winRes = x.leg, x.res
			for _, c := range cancels {
				c() // other phones stop ringing
			}
		case x.leg != nil:
			// a second phone answered at the same time: hang it up again.
			go func(l *leg) {
				_ = l.client.Ack(context.Background())
				_ = l.client.Bye(context.Background())
				l.close(s)
			}(x.leg)
		default:
			lastErr = x.err
			if x.code > finalCode && x.code != 487 {
				finalCode = x.code
			}
		}
	}
	if winner == nil {
		for _, c := range cancels {
			c()
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("nobody answered")
		}
		if finalCode == 0 && ctx.Err() != nil {
			finalCode = 487
		}
		return ringResult{code: finalCode, err: lastErr}
	}
	answer, _ := parseSDP(winRes.Body())
	return ringResult{leg: winner, answer: answer, finish: func() { _ = winner.client.Ack(context.Background()) }}
}
