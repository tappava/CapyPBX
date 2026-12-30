package sip

import (
	"context"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"

	"capypbx/internal/dialplan"
	"capypbx/internal/phonebook"
	"capypbx/internal/store"
)

type routedExternal struct {
	externalTarget
	display string // dialed number without trunk prefix
}

// routeExternal finds the outbound route and a free trunk for a dialed
// number. perms = the extension whose permissions apply (nil = no check).
func (s *Server) routeExternal(ctx context.Context, number string, perms *store.Extension) (routedExternal, int) {
	log := s.log.With("dialed", number)
	dialed := dialplan.Clean(number)
	if dialed == "" {
		return routedExternal{}, 404
	}
	routes, err := s.st.ListOutboundRoutes(ctx)
	if err != nil {
		log.Error("load routes", "err", err)
		return routedExternal{}, 500
	}
	route, rest, ok := dialplan.MatchOutbound(routes, dialed)
	if !ok && dialplan.IsEmergency(dialed) {
		// emergency call without trunk prefix: take the first active route
		for _, r := range routes {
			if r.Enabled {
				route, rest, ok = r, dialed, true
				break
			}
		}
	}
	if !ok {
		return routedExternal{}, 404
	}
	candidates := []int64{route.TrunkID}
	if route.FallbackTrunkID != nil {
		candidates = append(candidates, *route.FallbackTrunkID)
	}
	p := store.Permissions{Internal: true, National: true, Mobile: true, International: true, Special: true}
	if perms != nil {
		if p, err = s.st.GetPermissions(ctx, perms.ID); err != nil {
			log.Error("load permissions", "err", err)
			return routedExternal{}, 500
		}
	}
	var rt *trunkRT
	denied := false
	for _, id := range candidates {
		s.trunkMu.Lock()
		cand := s.trunks[id]
		s.trunkMu.Unlock()
		if cand == nil {
			continue
		}
		kind := dialplan.Classify(rest, cand.cfg.CountryCode)
		if perms != nil && (!dialplan.Allowed(p, kind) || (kind != dialplan.KindEmergency && !dialplan.TrunkAllowed(p, id))) {
			denied = true
			log.Info("not permitted", "ext", perms.Number, "kind", kind, "trunk", cand.cfg.Name)
			continue
		}
		if cand.usable() {
			rt = cand
			break
		}
		log.Info("trunk not available", "trunk", cand.cfg.Name, "state", cand.status().State)
	}
	if rt == nil {
		if denied {
			return routedExternal{}, 403
		}
		return routedExternal{}, 503
	}
	cid := ""
	if perms != nil {
		cid = perms.OutboundCID
	}
	if cid == "" {
		cid = rt.cfg.DefaultCID
	}
	if cid != "" && (strings.HasPrefix(cid, "0") || strings.HasPrefix(cid, "+")) {
		cid = dialplan.FormatForTrunk(cid, rt.cfg)
	}
	t := routedExternal{externalTarget: externalTarget{rt: rt, dial: dialplan.FormatForTrunk(rest, rt.cfg), cid: cid, hide: perms != nil && perms.HideNumber}, display: rest}
	log.Info("outbound", "trunk", rt.cfg.Name, "number", t.dial, "cid", cid, "hidden", t.hide)
	return t, 0
}

// onTrunkInvite accepts a call from the provider and forwards it via the
// inbound routes.
func (s *Server) onTrunkInvite(ctx context.Context, req *sip.Request, tx sip.ServerTransaction, rt *trunkRT) {
	called := req.Recipient.User
	if strings.HasPrefix(called, trunkContactPrefix) || called == "" || called == rt.cfg.Username && rt.cfg.BaseNumber != "" {
		if to := req.To(); to != nil && to.Address.User != "" {
			called = to.Address.User
		}
	}
	// caller: P-Asserted-Identity takes precedence over From
	callerNum, callerName := "", ""
	if f := req.From(); f != nil {
		callerNum, callerName = f.Address.User, f.DisplayName
	}
	if h := req.GetHeader("P-Asserted-Identity"); h != nil {
		if u := uriUser(h.Value()); u != "" {
			callerNum = u
		}
	}
	if strings.EqualFold(callerNum, "anonymous") || dialplan.Clean(callerNum) == "" {
		callerNum = ""
	} else {
		callerNum = dialplan.InboundCaller(callerNum, rt.cfg)
	}
	log := s.log.With("trunk", rt.cfg.Name, "called", called, "caller", callerNum)
	contact := s.lookupContact(ctx, callerNum)
	if contact != nil && contact.Name != "" {
		callerName = contact.Name
	}

	if rt.cfg.Channels > 0 && int(rt.calls.Load()) >= rt.cfg.Channels {
		log.Info("all trunk channels busy")
		respond(req, tx, 486, "Busy Here")
		return
	}
	routes, err := s.st.ListInboundRoutes(ctx)
	if err != nil {
		log.Error("load routes", "err", err)
		respond(req, tx, 500, "Server Internal Error")
		return
	}
	vip := contact != nil && contact.VIPType != "" && contact.VIPTarget != ""
	if !vip && s.screenCaller(ctx, req, tx, rt, callerNum, callerName, called, log) {
		return
	}
	kind, target := "", ""
	if vip {
		// VIP caller: bypass the inbound routes
		if d, code := s.resolveTarget(ctx, contact.VIPType, contact.VIPTarget); code == 0 {
			log.Info("vip caller", "contact", contact.Name, "type", contact.VIPType)
			s.inbound(req, tx, rt, callerNum, callerName, d)
			return
		}
		log.Warn("vip target does not exist", "contact", contact.Name)
	}
	if route, ok := dialplan.MatchInbound(routes, rt.cfg, called); ok {
		kind, target = route.TargetType, route.Target
		if route.ScheduleID != nil && route.OffhoursTarget != "" {
			if sc, err := s.st.GetSchedule(ctx, *route.ScheduleID); err == nil && !dialplan.Open(sc, time.Now()) {
				kind, target = route.OffhoursTargetType, route.OffhoursTarget
				log.Info("outside of hours", "schedule", sc.Name)
			}
		}
		if r, ok := s.activeTimeRule(ctx, store.RuleOwnerRoute, route.ID, time.Now()); ok {
			kind, target = r.TargetType, r.Target
			log.Info("time rule redirects call", "rule", r.ID)
		}
		log = log.With("route", route.Name)
	} else if dw := dialplan.Durchwahl(called, rt.cfg); dw != "" {
		// no route: extension suffix = internally dialable number (extension, group, chain)
		d, code := s.resolve(ctx, dw, nil, true)
		if code != 0 || d.kind == destExternal {
			log.Info("unknown extension suffix", "durchwahl", dw)
			respond(req, tx, 404, "Not Found")
			return
		}
		s.inbound(req, tx, rt, callerNum, callerName, d)
		return
	}
	if target == "" {
		log.Info("no inbound route")
		respond(req, tx, 404, "Not Found")
		return
	}
	if kind == "" {
		kind = destExtension
	}
	d, code := s.resolveTarget(ctx, kind, target)
	if code != 0 {
		log.Warn("target of the inbound route does not exist", "type", kind, "target", target)
		respond(req, tx, 404, "Not Found")
		return
	}
	s.inbound(req, tx, rt, callerNum, callerName, d)
}

func (s *Server) inbound(req *sip.Request, tx sip.ServerTransaction, rt *trunkRT, num, name string, d dest) {
	if name == "" && num == "" {
		name = "Anonym"
	}
	s.runCall(req, tx, endpoint{party: Party{Number: num, Name: name}, trunk: rt}, d, "inbound")
}

// uriUser extracts the user part from "<sip:+4930123@host>" or "Name <tel:+49...>".
func uriUser(v string) string {
	if i := strings.Index(v, "<"); i >= 0 {
		v = v[i+1:]
		if j := strings.Index(v, ">"); j >= 0 {
			v = v[:j]
		}
	}
	v = strings.TrimSpace(v)
	for _, p := range []string{"sips:", "sip:", "tel:"} {
		v = strings.TrimPrefix(v, p)
	}
	if i := strings.IndexAny(v, "@;?"); i >= 0 {
		v = v[:i]
	}
	return v
}

// lookupContact finds the phonebook entry of an external caller (nil = none).
func (s *Server) lookupContact(ctx context.Context, number string) *store.Contact {
	if s.prov == nil || number == "" {
		return nil
	}
	contacts, err := s.st.ListContacts(ctx, "", "")
	if err != nil {
		return nil
	}
	c, ok := phonebook.Match(contacts, number, s.prov.CountryCode(ctx))
	if !ok {
		return nil
	}
	return &c
}
