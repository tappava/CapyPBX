package sip

import (
	"context"
	"time"

	"capypbx/internal/dialplan"
	"capypbx/internal/store"
)

type timeDepthKey struct{}

// maxTimeHops limits how often time rules may redirect one call, so that
// rules pointing at each other cannot loop.
const maxTimeHops = 4

// timeRouted applies the time rules of a group or chain: the first enabled
// rule whose schedule state matches redirects the call to its target.
func (s *Server) timeRouted(ctx context.Context, d dest) (dest, int) {
	var owner string
	var id int64
	switch {
	case d.kind == destGroup && d.group != nil:
		owner, id = store.RuleOwnerGroup, d.group.ID
	case d.kind == destChain && d.chain != nil:
		owner, id = store.RuleOwnerChain, d.chain.ID
	default:
		return d, 0
	}
	if r, ok := s.activeTimeRule(ctx, owner, id, time.Now()); ok {
		hops, _ := ctx.Value(timeDepthKey{}).(int)
		if hops >= maxTimeHops {
			s.log.Warn("time rules: too many redirects", "owner", owner, "id", id)
			return d, 0
		}
		ctx = context.WithValue(ctx, timeDepthKey{}, hops+1)
		s.log.Info("time rule redirects call", "owner", owner, "id", id, "rule", r.ID, "target_type", r.TargetType, "target", r.Target)
		nd, code := s.resolveTarget(ctx, r.TargetType, r.Target)
		if code != 0 {
			s.log.Warn("time rule target unavailable", "rule", r.ID, "code", code)
			return d, 0
		}
		return nd, 0
	}
	return d, 0
}

// activeTimeRule returns the first rule of an owner that applies at t.
func (s *Server) activeTimeRule(ctx context.Context, owner string, id int64, t time.Time) (store.TimeRule, bool) {
	rules, err := s.st.TimeRulesFor(ctx, owner, id)
	if err != nil || len(rules) == 0 {
		return store.TimeRule{}, false
	}
	for _, r := range rules {
		sc, err := s.st.GetSchedule(ctx, r.ScheduleID)
		if err != nil {
			continue
		}
		if dialplan.Open(sc, t) == (r.ActiveWhen == "open") {
			return r, true
		}
	}
	return store.TimeRule{}, false
}
