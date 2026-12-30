package sip

import (
	"context"
	"sort"
	"time"

	"github.com/emiago/sipgo/sip"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

// Call parking: a blind transfer to the park number (70) puts the other
// party on the first free slot (71…79), a transfer to a slot puts it there.
// The parked caller hears music; any phone dials the slot to take the call.
// After the timeout it rings back at the person who parked it.

// parkSlot is an occupied parking slot.
type parkSlot struct {
	Slot     string    `json:"slot"`
	CallID   string    `json:"call_id"`
	Caller   Party     `json:"caller"`
	ParkedBy string    `json:"parked_by"`
	Since    time.Time `json:"since"`
	call     *Call
	r        *ringer // waits for the extension that takes the call
}

// ParkedCall is an occupied slot for the API.
type ParkedCall struct {
	Slot     string    `json:"slot" example:"71"`
	CallID   string    `json:"call_id"`
	Caller   Party     `json:"caller"`
	ParkedBy string    `json:"parked_by" doc:"Extension that parked the call"`
	Since    time.Time `json:"since"`
}

// ParkedCalls returns the occupied slots.
func (s *Server) ParkedCalls() []ParkedCall {
	s.parkMu.Lock()
	defer s.parkMu.Unlock()
	out := []ParkedCall{}
	for _, p := range s.parked {
		out = append(out, ParkedCall{Slot: p.Slot, CallID: p.CallID, Caller: p.Caller, ParkedBy: p.ParkedBy, Since: p.Since})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out
}

func (s *Server) parkSettings(ctx context.Context) store.ParkSettings {
	p, err := s.st.GetParkSettings(ctx)
	if err != nil {
		return store.DefaultParkSettings
	}
	return p
}

// parkDest returns the park target for a number (slot "" = first free).
func (s *Server) parkDest(ctx context.Context, number string) (dest, bool) {
	p := s.parkSettings(ctx)
	if !p.Owns(number) {
		return dest{}, false
	}
	slot := number
	if number == p.Number {
		slot = ""
	}
	return dest{kind: destPark, arg: slot, party: Party{Number: number, Name: number}}, true
}

// claimSlot reserves a slot (slot "" = first free). Returns "" if none is free.
func (s *Server) claimSlot(ctx context.Context, slot string, ps *parkSlot) string {
	p := s.parkSettings(ctx)
	s.parkMu.Lock()
	defer s.parkMu.Unlock()
	cands := []string{slot}
	if slot == "" {
		cands = p.SlotNumbers()
	}
	for _, c := range cands {
		if _, taken := s.parked[c]; !taken {
			ps.Slot = c
			s.parked[c] = ps
			return c
		}
	}
	return ""
}

func (s *Server) releaseSlot(slot string, ps *parkSlot) {
	s.parkMu.Lock()
	if s.parked[slot] == ps {
		delete(s.parked, slot)
	}
	s.parkMu.Unlock()
	s.publishPark(slot)
}

func (s *Server) publishPark(slot string) {
	s.bus.Publish(events.ParkChanged, map[string]any{"slot": slot, "parked": s.ParkedCalls()})
	s.notifyWatchers(slot)
}

// runPark serves the parked side: music until somebody takes the call,
// then ring back at the person who parked it, then the fallback.
func (as *appSession) runPark(d dest) (*dest, bool) {
	s := as.s
	ctx := as.ctx
	ps := &parkSlot{CallID: as.call.ID, Caller: as.caller, ParkedBy: d.parkedBy, Since: time.Now().UTC(), call: as.call}
	slot := s.claimSlot(ctx, d.arg, ps)
	if slot == "" {
		as.log.Info("park: no free slot", "wanted", d.arg)
		as.say(as.sys("park_full"))
		return as.parkReturn(d.parkedBy)
	}
	as.log.Info("call parked", "slot", slot, "by", d.parkedBy)
	as.call.mu.Lock()
	as.call.To = Party{Number: slot, Name: slot}
	as.call.toExt = false
	as.call.mu.Unlock()
	cfg := s.parkSettings(ctx)
	as.sess.SetBackground(s.musicSource(ctx, nil, as.lang))
	out, ok := s.connectWith(ctx, as.call, as.side, as.caller, as.log, func(ctx context.Context, r *ringer) outcome {
		r.mu.Lock()
		r.active++ // the slot itself: a retriever delivers into the ringer
		r.mu.Unlock()
		s.parkMu.Lock()
		ps.r = r
		s.parkMu.Unlock()
		s.publishPark(slot)
		res, why := r.wait(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
		s.parkMu.Lock()
		ps.r = nil
		s.parkMu.Unlock()
		return s.outcomeOf(r, res, why)
	})
	s.releaseSlot(slot, ps)
	if ok {
		as.log.Info("parked call taken", "slot", slot)
		return nil, true
	}
	if ctx.Err() != nil {
		return nil, false
	}
	if out.local != nil {
		return out.local, false
	}
	as.log.Info("park: timeout", "slot", slot)
	return as.parkReturn(d.parkedBy)
}

// parkReturn rings back at the person who parked the call, then the fallback.
func (as *appSession) parkReturn(by string) (*dest, bool) {
	s := as.s
	ctx := as.ctx
	as.sess.SetBackground(nil)
	if by != "" {
		if ext, err := s.st.GetExtensionByNumber(ctx, by); err == nil {
			back := dest{kind: destExtension, party: Party{Number: ext.Number, Name: ext.Name}, ext: &ext}
			as.sess.SetBackground(s.musicSource(ctx, nil, as.lang))
			rctx, cancel := context.WithTimeout(ctx, maxRingTime)
			out, ok := s.connectWith(rctx, as.call, as.side, as.caller, as.log, func(ctx context.Context, r *ringer) outcome {
				return s.ringDest(ctx, r, back, 0)
			})
			cancel()
			if ok || ctx.Err() != nil {
				return nil, ok
			}
			if out.local != nil {
				return out.local, false
			}
		}
	}
	cfg := s.parkSettings(ctx)
	if cfg.Fallback != "" {
		if d, code := s.resolveTarget(ctx, cfg.FallbackType, cfg.Fallback); code == 0 {
			return &d, false
		}
	}
	return nil, false
}

// retrievePark answers an extension that dials an occupied slot and puts it
// into the parked call. Returns false if the slot is empty.
func (s *Server) retrievePark(ctx context.Context, req *sip.Request, tx sip.ServerTransaction, picker store.Extension, slot string) bool {
	s.parkMu.Lock()
	ps := s.parked[slot]
	var r *ringer
	if ps != nil {
		r = ps.r
	}
	s.parkMu.Unlock()
	if ps == nil || r == nil {
		return false
	}
	log := s.log.With("picker", picker.Number, "slot", slot)
	ps.call.mu.Lock()
	codec := ps.call.Codec
	ps.call.mu.Unlock()
	s.answerIntoRinger(req, tx, picker, ps.call, r, []string{codec}, "park:"+slot, log)
	return true
}

// parkSlotStatus is the BLF view of a slot: the parked call or nothing.
func (s *Server) parkSlotStatus(number string) (StatusInfo, bool) {
	p := s.parkSettings(context.Background())
	if !p.Owns(number) || number == p.Number {
		return StatusInfo{}, false
	}
	si := StatusInfo{Number: number, Status: StatusIdle}
	s.parkMu.Lock()
	ps := s.parked[number]
	s.parkMu.Unlock()
	if ps != nil {
		info := ps.call.Info()
		info.From, info.To = ps.Caller, Party{Number: number, Name: number}
		si.Status, si.Call = StatusBusy, &info
	}
	return si, true
}

// ParkSlotNumbers lists all slot numbers (for BLF keys in the web UI).
func (s *Server) ParkSlotNumbers(ctx context.Context) []string {
	p := s.parkSettings(ctx)
	if !p.Enabled {
		return nil
	}
	return p.SlotNumbers()
}
