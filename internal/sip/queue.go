package sip

import (
	"context"
	"slices"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
)

// queueEntry is a waiting caller.
type queueEntry struct {
	call    *Call
	caller  Party
	entered time.Time
}

// QueueCaller is a waiting caller (API).
type QueueCaller struct {
	CallID   string    `json:"call_id"`
	Caller   Party     `json:"caller"`
	Position int       `json:"position"`
	Since    time.Time `json:"since"`
	WaitS    int       `json:"wait_s"`
}

// AgentLive is an agent's state (API).
type AgentLive struct {
	store.Agent
	Status string `json:"status" enum:"available,busy,ringing,wrapup,paused,logged_out,offline" doc:"Current state"`
}

// QueueLive is the live state of a queue.
type QueueLive struct {
	QueueID int64         `json:"queue_id"`
	Waiting []QueueCaller `json:"waiting"`
	Agents  []AgentLive   `json:"agents"`
}

// QueueLiveState returns waiting callers and agent status.
func (s *Server) QueueLiveState(ctx context.Context, q store.Queue) QueueLive {
	out := QueueLive{QueueID: q.ID, Waiting: []QueueCaller{}, Agents: []AgentLive{}}
	s.queueMu.Lock()
	for i, e := range s.queueWait[q.ID] {
		out.Waiting = append(out.Waiting, QueueCaller{CallID: e.call.ID, Caller: e.caller, Position: i + 1, Since: e.entered, WaitS: int(time.Since(e.entered).Seconds())})
	}
	s.queueMu.Unlock()
	for _, a := range q.Agents {
		out.Agents = append(out.Agents, AgentLive{Agent: a, Status: s.agentStatus(ctx, q, a)})
	}
	return out
}

func (s *Server) agentStatus(ctx context.Context, q store.Queue, a store.Agent) string {
	if !a.LoggedIn {
		return "logged_out"
	}
	if a.Paused {
		return "paused"
	}
	ext, err := s.st.GetExtensionByNumber(ctx, a.Number)
	if err != nil {
		return "offline"
	}
	switch s.extState(ext, nil) {
	case outOffline:
		return "offline"
	case outBusy:
		s.mu.Lock()
		ringing := s.ringingIn[a.Number] > 0
		s.mu.Unlock()
		if ringing {
			return "ringing"
		}
		return "busy"
	}
	s.mu.Lock()
	last := s.lastCall[a.Number]
	s.mu.Unlock()
	if time.Since(last) < time.Duration(q.WrapupSeconds)*time.Second {
		return "wrapup"
	}
	return "available"
}

func (s *Server) publishQueue(q store.Queue) {
	s.bus.Publish(events.QueueStatus, s.QueueLiveState(context.Background(), q))
}

func (s *Server) queueJoin(q store.Queue, e *queueEntry) {
	s.queueMu.Lock()
	s.queueWait[q.ID] = append(s.queueWait[q.ID], e)
	s.queueMu.Unlock()
	s.publishQueue(q)
}

func (s *Server) queueLeave(q store.Queue, e *queueEntry) {
	s.queueMu.Lock()
	s.queueWait[q.ID] = slices.DeleteFunc(s.queueWait[q.ID], func(x *queueEntry) bool { return x == e })
	if len(s.queueWait[q.ID]) == 0 {
		delete(s.queueWait, q.ID)
	}
	s.queueMu.Unlock()
	s.publishQueue(q)
}

func (s *Server) queuePosition(id int64, e *queueEntry) int {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	return slices.Index(s.queueWait[id], e) + 1
}

// runQueue: the caller waits with music and position announcements until an agent
// answers or the overflow applies. Returns the overflow target or connected.
func (as *appSession) runQueue(q store.Queue) (*dest, bool) {
	s := as.s
	e := &queueEntry{call: as.call, caller: as.caller, entered: time.Now()}
	stat := store.QueueCall{QueueID: q.ID, CallerNumber: as.caller.Number, EnteredAt: e.entered.UTC()}
	s.queueJoin(q, e)
	defer s.queueLeave(q, e)
	log := as.log.With("queue", q.Name)
	log.Info("caller in queue")
	finish := func(result string) {
		stat.Result = result
		stat.WaitS = int(time.Since(e.entered).Seconds())
		if err := s.st.AddQueueCall(context.Background(), stat); err != nil {
			log.Error("statistics", "err", err)
		}
	}

	// greeting, then music in the background
	if !as.say(as.prompt(q.WelcomePromptID, "queue_welcome")) {
		finish("abandoned")
		return nil, false
	}
	music := s.musicSource(as.ctx, q.PlaylistID, as.lang)
	as.sess.SetBackground(music)

	// position announcement in its own goroutine
	annCtx, stopAnn := context.WithCancel(as.ctx)
	defer stopAnn()
	if q.AnnouncePosition {
		go func() {
			every := time.Duration(max(q.AnnounceSeconds, 10)) * time.Second
			next := time.Duration(0)
			for {
				select {
				case <-annCtx.Done():
					return
				case <-time.After(next):
				}
				next = every
				pos := s.queuePosition(q.ID, e)
				if pos <= 0 {
					return
				}
				_, _ = as.sess.PlayAll(annCtx, false, as.sys("queue_position"), prompts.Number(as.lang, pos))
			}
		}()
	}

	deadline := e.entered.Add(time.Duration(max(q.MaxWaitSeconds, 5)) * time.Second)
	for {
		if as.ctx.Err() != nil {
			finish("abandoned")
			log.Info("caller hung up in the queue")
			return nil, false
		}
		if cur, err := s.st.GetQueue(as.ctx, q.ID); err == nil {
			q.Agents = cur.Agents
		}
		loggedIn := 0
		var avail []string
		for _, a := range q.Agents {
			if a.LoggedIn {
				loggedIn++
			}
			if s.agentStatus(as.ctx, q, a) == "available" {
				avail = append(avail, a.Number)
			}
		}
		if time.Now().After(deadline) || (q.OverflowNoAgents && loggedIn == 0) {
			stopAnn()
			as.sess.Stop()
			finish("overflow")
			log.Info("overflow", "logged_in", loggedIn, "type", q.OverflowType, "target", q.OverflowTarget)
			return as.overflow(q)
		}
		pos := s.queuePosition(q.ID, e)
		if pos > 0 && len(avail) >= pos {
			g := store.Group{ID: -q.ID, Name: q.Name, Strategy: q.Strategy, RingSeconds: q.RingSeconds, Members: avail}
			if g.Strategy == store.StrategySimultaneous {
				g.RingSeconds = max(q.RingSeconds, 5)
			}
			ringFor := time.Duration(len(avail)*max(q.RingSeconds, 5)) * time.Second
			if g.Strategy == store.StrategySimultaneous {
				ringFor = time.Duration(max(q.RingSeconds, 5)) * time.Second
			}
			ctx, cancel := context.WithDeadline(as.ctx, deadline)
			out, ok := s.connectWith(ctx, as.call, as.side, as.caller, log, func(ctx context.Context, r *ringer) outcome {
				if s.ringGroup(ctx, r, g) == 0 {
					return outcome{reason: outBusy}
				}
				res, why := r.wait(ctx, ringFor)
				return s.outcomeOf(r, res, why)
			})
			cancel()
			if ok {
				stopAnn()
				stat.Agent = out.winner.party.Number
				finish("answered")
				log.Info("agent answered", "agent", stat.Agent, "wait_s", stat.WaitS)
				return nil, true
			}
			continue
		}
		select {
		case <-as.ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// overflow returns the overflow target (nil = prompt and hang up).
func (as *appSession) overflow(q store.Queue) (*dest, bool) {
	as.sess.SetBackground(nil)
	if q.OverflowType != "" && q.OverflowTarget != "" {
		if d, code := as.s.resolveTarget(as.ctx, q.OverflowType, q.OverflowTarget); code == 0 {
			if !d.isLocal() {
				as.say(as.sys("connecting"))
			}
			return &d, false
		}
		as.log.Warn("overflow target missing", "type", q.OverflowType, "target", q.OverflowTarget)
	}
	as.say(as.sys("queue_unavailable"), as.sys("goodbye"))
	return nil, false
}

// agentCode: *45 log in, *46 log out, *47 toggle pause (all queues).
func (as *appSession) agentCode(code string) {
	s := as.s
	if as.ext == nil {
		as.say(as.sys("error"))
		return
	}
	num := as.ext.Number
	var key string
	var n int
	var err error
	t, f := true, false
	switch code {
	case store.FeatAgentLogin:
		n, err = s.st.SetAgentState(as.ctx, 0, num, &t, &f)
		key = "agent_logged_in"
	case store.FeatAgentLogout:
		n, err = s.st.SetAgentState(as.ctx, 0, num, &f, &f)
		key = "agent_logged_out"
	case store.FeatAgentPause:
		if s.st.AgentPaused(as.ctx, num) {
			n, err = s.st.SetAgentState(as.ctx, 0, num, nil, &f)
			key = "agent_unpaused"
		} else {
			n, err = s.st.SetAgentState(as.ctx, 0, num, nil, &t)
			key = "agent_paused"
		}
	}
	if err != nil || n == 0 {
		as.say(as.sys("not_found"), as.sys("goodbye"))
		return
	}
	as.log.Info("agent", "ext", num, "action", key)
	if qs, err := s.st.ListQueues(context.Background()); err == nil {
		for _, q := range qs {
			s.publishQueue(q)
		}
	}
	as.say(as.sys(key), media.Silence(300*time.Millisecond))
}
