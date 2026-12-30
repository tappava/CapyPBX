package api

import (
	"context"
	"net/http"
	"strconv"
)

// checkTarget checks a call target (kind + value): extension (number),
// group/chain/queue/IVR/voicemail (ID) or an external number.
func (a *API) checkTarget(ctx context.Context, kind, target string) error {
	id, _ := strconv.ParseInt(target, 10, 64)
	var err error
	switch kind {
	case "extension":
		_, err = a.Store.GetExtensionByNumber(ctx, target)
	case "group":
		_, err = a.Store.GetGroup(ctx, id)
	case "chain":
		_, err = a.Store.GetChain(ctx, id)
	case "queue":
		_, err = a.Store.GetQueue(ctx, id)
	case "ivr":
		_, err = a.Store.GetIVR(ctx, id)
	case "voicemail":
		_, err = a.Store.GetMailbox(ctx, id)
	case "external":
		if !forwardRE.MatchString(target) {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.number_required")
		}
		return nil
	default:
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
	}
	if err != nil {
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", target)
	}
	return nil
}

// refUsed prevents deleting targets that something still refers to.
func (a *API) refUsed(ctx context.Context, kind string, id int64) error {
	sid := strconv.FormatInt(id, 10)
	inUse := func(name string) error {
		return a.errorf(ctx, http.StatusConflict, "api.error.in_use", "name", name)
	}
	routes, err := a.Store.ListInboundRoutes(ctx)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	for _, r := range routes {
		if (r.TargetType == kind && r.Target == sid) || (r.OffhoursTargetType == kind && r.OffhoursTarget == sid) {
			return inUse(r.Name)
		}
	}
	chains, err := a.Store.ListChains(ctx)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	for _, c := range chains {
		for _, st := range c.Steps {
			if st.TargetType == kind && st.Target == sid {
				return inUse(c.Name)
			}
		}
	}
	queues, err := a.Store.ListQueues(ctx)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	for _, q := range queues {
		if q.OverflowType == kind && q.OverflowTarget == sid && !(kind == "queue" && q.ID == id) {
			return inUse(q.Name)
		}
	}
	ivrs, err := a.Store.ListIVRs(ctx)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	for _, v := range ivrs {
		if kind == "ivr" && v.ID == id {
			continue
		}
		if v.TimeoutType == kind && v.TimeoutTarget == sid {
			return inUse(v.Name)
		}
		for _, o := range v.Options {
			if o.ActionType == kind && o.Target == sid {
				return inUse(v.Name)
			}
		}
	}
	rules, err := a.Store.ListTimeRules(ctx)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	for _, r := range rules {
		if r.TargetType == kind && r.Target == sid {
			return inUse(a.I18n.T(lang(ctx), "timectl.rule"))
		}
	}
	return nil
}
