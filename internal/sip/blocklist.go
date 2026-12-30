package sip

import (
	"context"
	"log/slog"
	"time"

	"github.com/emiago/sipgo/sip"

	"capypbx/internal/dialplan"
	"capypbx/internal/events"
	"capypbx/internal/store"
)

// screenCaller applies the block list and the policy for anonymous callers
// to an inbound trunk call. Returns true if the call was handled (rejected,
// announced or redirected).
func (s *Server) screenCaller(ctx context.Context, req *sip.Request, tx sip.ServerTransaction, rt *trunkRT, num, name, called string, log *slog.Logger) bool {
	var action, targetType, target, reason, pattern string
	if num == "" {
		p, err := s.st.GetAnonymousPolicy(ctx)
		if err != nil || p.Action == "" || p.Action == "allow" {
			return false
		}
		if p.ScheduleID != nil {
			if sc, err := s.st.GetSchedule(ctx, *p.ScheduleID); err == nil && dialplan.Open(sc, time.Now()) {
				return false
			}
		}
		action, targetType, target, reason = p.Action, p.TargetType, p.Target, "anonymous"
	} else {
		entries, err := s.st.ActiveBlockEntries(ctx)
		if err != nil {
			log.Error("load block list", "err", err)
			return false
		}
		found := false
		for _, b := range entries {
			if dialplan.BlockMatch(b.Pattern, num, rt.cfg) {
				action, targetType, target, reason, pattern = b.Action, b.TargetType, b.Target, "blocklist", b.Pattern
				_ = s.st.BlockHit(ctx, b.ID)
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	log.Info("caller screened", "reason", reason, "pattern", pattern, "action", action)
	s.bus.Publish(events.BlocklistHit, map[string]any{"caller": num, "called": called, "reason": reason, "pattern": pattern, "action": action, "trunk": rt.cfg.Name})
	switch action {
	case store.BlockAnnounce:
		key := "blocked"
		if reason == "anonymous" {
			key = "anonymous_rejected"
		}
		s.inbound(req, tx, rt, num, name, dest{kind: destMessage, arg: key, party: Party{Number: called, Name: key}})
		return true
	case store.BlockTarget:
		if d, code := s.resolveTarget(ctx, targetType, target); code == 0 {
			s.inbound(req, tx, rt, num, name, d)
			return true
		}
		log.Warn("target of the block list does not exist", "type", targetType, "target", target)
	}
	respond(req, tx, 603, "Decline")
	now := time.Now().UTC()
	id := rt.cfg.ID
	rec := store.CallRecord{CallID: newID(), Direction: "inbound", FromNumber: num, FromName: name, ToNumber: called,
		Result: "blocked", StartedAt: now, EndedAt: &now, TrunkID: &id, Path: called + " (" + rt.cfg.Name + ")"}
	if err := s.st.InsertCallRecord(context.Background(), &rec); err != nil {
		log.Error("write call record", "err", err)
	}
	return true
}
