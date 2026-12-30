package sip

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
)

// Conference rooms: every caller of a room number is served by the PBX
// (PIN check, prompts) and then joins the room's mixer. Every 20 ms the
// mixer takes one block from each participant, adds them up and sends each
// participant the sum without their own voice.

// ConferenceMember is a participant as the API shows it.
type ConferenceMember struct {
	ID       int64     `json:"id"`
	CallID   string    `json:"call_id"`
	Number   string    `json:"number"`
	Name     string    `json:"name"`
	Host     bool      `json:"host" doc:"Joined with the host PIN"`
	Muted    bool      `json:"muted"`
	Waiting  bool      `json:"waiting" doc:"Waits for a host (hears music)"`
	JoinedAt time.Time `json:"joined_at"`
}

type conference struct {
	s       *Server
	room    store.ConferenceRoom
	mu      sync.Mutex
	members map[int64]*confMember
	nextID  int64
	stop    chan struct{}
}

type confMember struct {
	id      int64
	call    *Call
	party   Party
	host    bool
	joined  time.Time
	sess    *media.Session
	muted   atomic.Bool
	waiting atomic.Bool

	mu  sync.Mutex
	in  []int16 // received, not yet mixed
	out []int16 // mixed, not yet sent

	wake   chan struct{} // a host joined
	ended  chan struct{} // the conference was ended (last host left)
	kicked chan struct{} // removed through the API
	once   sync.Once
}

// mixer buffers: at most this much audio waits per participant.
const (
	confMaxIn  = 6 * media.FrameSamples
	confMaxOut = 4 * media.FrameSamples
)

var errConfFull = errors.New("conference full")

// joinConference adds a participant (the session already talks to them).
func (s *Server) joinConference(room store.ConferenceRoom, call *Call, party Party, host bool, sess *media.Session) (*conference, *confMember, error) {
	s.confMu.Lock()
	c := s.confs[room.ID]
	if c == nil {
		c = &conference{s: s, room: room, members: map[int64]*confMember{}, stop: make(chan struct{})}
		s.confs[room.ID] = c
		go c.mix()
	}
	c.mu.Lock()
	c.room = room
	if len(c.members) >= room.MaxMembers {
		if len(c.members) == 0 {
			delete(s.confs, room.ID)
			close(c.stop)
		}
		c.mu.Unlock()
		s.confMu.Unlock()
		return nil, nil, errConfFull
	}
	c.nextID++
	m := &confMember{id: c.nextID, call: call, party: party, host: host, joined: time.Now().UTC(), sess: sess,
		wake: make(chan struct{}, 1), ended: make(chan struct{}), kicked: make(chan struct{})}
	hostHere := host
	for _, o := range c.members {
		if o.host {
			hostHere = true
		}
	}
	if room.WaitForHost && room.HostPIN != "" && !hostHere {
		m.waiting.Store(true)
	}
	if host {
		for _, o := range c.members {
			if o.waiting.CompareAndSwap(true, false) {
				select {
				case o.wake <- struct{}{}:
				default:
				}
			}
		}
	}
	c.members[m.id] = m
	c.mu.Unlock()
	s.confMu.Unlock()
	sess.SetListener(m.receive)
	s.confChanged(c)
	return c, m, nil
}

// leaveConference removes a participant.
func (s *Server) leaveConference(c *conference, m *confMember) {
	m.sess.SetListener(nil)
	c.mu.Lock()
	delete(c.members, m.id)
	var rest []*confMember
	hostLeft := m.host
	for _, o := range c.members {
		rest = append(rest, o)
		if o.host {
			hostLeft = false
		}
	}
	endAll := hostLeft && c.room.EndWithHost && len(rest) > 0
	c.mu.Unlock()
	if endAll {
		for _, o := range rest {
			o.once.Do(func() { close(o.ended) })
		}
	} else {
		c.tone(m.id, 500)
	}
	s.dropIfEmpty(c)
	s.confChanged(c)
}

// dropIfEmpty stops the mixer of an empty room.
func (s *Server) dropIfEmpty(c *conference) {
	s.confMu.Lock()
	defer s.confMu.Unlock()
	c.mu.Lock()
	empty := len(c.members) == 0
	c.mu.Unlock()
	if empty && s.confs[c.room.ID] == c {
		delete(s.confs, c.room.ID)
		close(c.stop)
	}
}

// confChanged tells the web UI and BLF keys.
func (s *Server) confChanged(c *conference) {
	c.mu.Lock()
	n, number, id := len(c.members), c.room.Number, c.room.ID
	c.mu.Unlock()
	s.bus.Publish(events.ConferenceChanged, map[string]any{"room_id": id, "number": number, "members": n})
	s.notifyWatchers(number)
}

// receive is called for every audio block of the participant.
func (m *confMember) receive(pcm []int16) {
	m.mu.Lock()
	m.in = append(m.in, pcm...)
	if len(m.in) > confMaxIn {
		m.in = m.in[len(m.in)-confMaxIn:]
	}
	m.mu.Unlock()
}

// Fill sends the participant their mix (media.Source).
func (m *confMember) Fill(f []int16) bool {
	m.mu.Lock()
	n := copy(f, m.out)
	m.out = m.out[n:]
	m.mu.Unlock()
	clear(f[n:])
	return true
}

// mix runs every 20 ms while the room has participants.
func (c *conference) mix() {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	sum := make([]int32, media.FrameSamples)
	var own [][]int16
	var list []*confMember
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
		}
		list = list[:0]
		c.mu.Lock()
		for _, m := range c.members {
			if !m.waiting.Load() {
				list = append(list, m)
			}
		}
		c.mu.Unlock()
		clear(sum)
		for len(own) < len(list) {
			own = append(own, make([]int16, media.FrameSamples))
		}
		for i, m := range list {
			f := own[i]
			m.mu.Lock()
			n := copy(f, m.in)
			m.in = m.in[n:]
			m.mu.Unlock()
			clear(f[n:])
			if m.muted.Load() {
				clear(f)
			}
			for k, v := range f {
				sum[k] += int32(v)
			}
		}
		for i, m := range list {
			f := own[i]
			out := make([]int16, media.FrameSamples)
			for k := range out {
				out[k] = clip16(sum[k] - int32(f[k]))
			}
			m.mu.Lock()
			m.out = append(m.out, out...)
			if len(m.out) > confMaxOut {
				m.out = m.out[len(m.out)-confMaxOut:]
			}
			m.mu.Unlock()
		}
	}
}

func clip16(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// tone plays a short tone to all participants except one (join/leave).
func (c *conference) tone(except int64, freq float64) {
	a := media.Tone(freq, 150*time.Millisecond, 0.2)
	c.mu.Lock()
	var list []*confMember
	for _, m := range c.members {
		if m.id != except && !m.waiting.Load() {
			list = append(list, m)
		}
	}
	c.mu.Unlock()
	for _, m := range list {
		go func() {
			ctx, cancel := context.WithTimeout(m.call.ctx, time.Second)
			defer cancel()
			_, _ = m.sess.Play(ctx, media.Clip(a), false)
		}()
	}
}

func (c *conference) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.members)
}

// runConference serves a caller of a conference room.
func (as *appSession) runConference(room store.ConferenceRoom) {
	host := false
	if room.PIN != "" || room.HostPIN != "" {
		ok := false
		for try := 0; try < 3 && !ok; try++ {
			d, err := as.ask(10*time.Second, as.sys("conf_enter_pin"))
			if err != nil {
				return
			}
			pin, err := as.sess.ReadDigits(as.ctx, d, 12, 10*time.Second, 5*time.Second)
			if err != nil {
				return
			}
			switch {
			case room.HostPIN != "" && pin == room.HostPIN:
				host, ok = true, true
			case pin == room.PIN:
				ok = true
			default:
				as.say(as.sys("vm_wrong_pin"))
			}
		}
		if !ok {
			as.say(as.sys("goodbye"))
			return
		}
	}
	c, m, err := as.s.joinConference(room, as.call, as.caller, host, as.sess)
	if err != nil {
		as.log.Info("conference full", "room", room.Number)
		as.say(as.sys("conf_full"), media.Silence(300*time.Millisecond))
		return
	}
	as.log.Info("conference joined", "room", room.Number, "host", host)
	defer func() {
		as.s.leaveConference(c, m)
		as.log.Info("conference left", "room", room.Number)
	}()
	if n := c.count(); n <= 1 {
		as.say(as.sys("conf_first"))
	} else if room.AnnounceCount {
		as.say(as.sys("conf_participants"), prompts.Number(as.lang, n))
	}
	if m.waiting.Load() {
		as.say(as.sys("conf_wait_leader"))
		as.sess.SetBackground(as.s.musicSource(as.ctx, nil, as.lang))
	} else {
		as.sess.SetBackground(m)
		c.tone(m.id, 800)
	}
	for {
		select {
		case <-as.ctx.Done():
			return
		case <-m.kicked:
			return
		case <-m.ended:
			as.sess.SetBackground(nil)
			as.say(as.sys("conf_locked"), media.Silence(300*time.Millisecond))
			return
		case <-m.wake:
			as.sess.SetBackground(m)
			c.tone(m.id, 800)
		case d := <-as.sess.Digits():
			switch d {
			case '*':
				if next, err := as.sess.ReadDigit(as.ctx, 2*time.Second); err == nil && next == '6' {
					muted := !m.muted.Load()
					as.s.muteMember(c, m, muted)
					as.say(as.sys(map[bool]string{true: "conf_muted", false: "conf_unmuted"}[muted]))
				}
			case '#':
				as.say(as.sys("conf_participants"), prompts.Number(as.lang, c.count()))
			}
		}
	}
}

func (s *Server) muteMember(c *conference, m *confMember, muted bool) {
	if m.muted.Swap(muted) != muted {
		s.confChanged(c)
	}
}

// conferenceDest returns the conference target of a number.
func (s *Server) conferenceDest(ctx context.Context, number string) (dest, bool) {
	r, err := s.st.GetConferenceRoomByNumber(ctx, number)
	if err != nil {
		return dest{}, false
	}
	return dest{kind: destConference, party: Party{Number: r.Number, Name: r.Name}, conf: &r}, true
}

// conferenceStatus is the BLF state of a room: busy while anyone is in it.
func (s *Server) conferenceStatus(number string) (StatusInfo, bool) {
	r, err := s.st.GetConferenceRoomByNumber(context.Background(), number)
	if err != nil {
		return StatusInfo{}, false
	}
	si := StatusInfo{Number: number, Status: StatusIdle}
	s.confMu.Lock()
	c := s.confs[r.ID]
	s.confMu.Unlock()
	if c != nil && c.count() > 0 {
		si.Status = StatusBusy
	}
	return si, true
}

// specialStatus is the BLF state of numbers that are not extensions
// (parking slots, conference rooms).
func (s *Server) specialStatus(number string) (StatusInfo, bool) {
	if si, ok := s.parkSlotStatus(number); ok {
		return si, true
	}
	return s.conferenceStatus(number)
}

func (s *Server) room(id int64) *conference {
	s.confMu.Lock()
	defer s.confMu.Unlock()
	return s.confs[id]
}

// ConferenceMembers lists the participants of a room.
func (s *Server) ConferenceMembers(roomID int64) []ConferenceMember {
	out := []ConferenceMember{}
	c := s.room(roomID)
	if c == nil {
		return out
	}
	c.mu.Lock()
	for _, m := range c.members {
		out = append(out, ConferenceMember{ID: m.id, CallID: m.call.ID, Number: m.party.Number, Name: m.party.Name, Host: m.host,
			Muted: m.muted.Load(), Waiting: m.waiting.Load(), JoinedAt: m.joined})
	}
	c.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ConferenceCounts returns the number of participants per room.
func (s *Server) ConferenceCounts() map[string]int {
	out := map[string]int{}
	s.confMu.Lock()
	list := make([]*conference, 0, len(s.confs))
	for _, c := range s.confs {
		list = append(list, c)
	}
	s.confMu.Unlock()
	for _, c := range list {
		c.mu.Lock()
		out[strconv.FormatInt(c.room.ID, 10)] = len(c.members)
		c.mu.Unlock()
	}
	return out
}

func (s *Server) member(roomID, memberID int64) (*conference, *confMember) {
	c := s.room(roomID)
	if c == nil {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c, c.members[memberID]
}

// MuteConferenceMember mutes or unmutes a participant.
func (s *Server) MuteConferenceMember(roomID, memberID int64, muted bool) bool {
	c, m := s.member(roomID, memberID)
	if m == nil {
		return false
	}
	s.muteMember(c, m, muted)
	return true
}

// KickConferenceMember removes a participant (their call ends).
func (s *Server) KickConferenceMember(roomID, memberID int64) bool {
	_, m := s.member(roomID, memberID)
	if m == nil {
		return false
	}
	m.once.Do(func() { close(m.kicked) })
	return true
}
