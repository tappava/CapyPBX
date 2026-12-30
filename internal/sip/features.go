package sip

import (
	"context"
	"regexp"
	"time"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/store"
)

// Feature codes that change an extension from the phone: forwarding,
// do not disturb, withheld number and blocking the last caller.

// SetExtensionChangedHook is called after a feature code changed an
// extension (the API publishes the change and resyncs phones).
func (s *Server) SetExtensionChangedHook(fn func(ctx context.Context, id int64)) { s.extChanged = fn }

var forwardTargetRE = regexp.MustCompile(`^\+?[0-9*#]{2,32}$`)

// ownExtension reloads the calling extension (as.ext may be outdated).
func (as *appSession) ownExtension() (store.Extension, bool) {
	if as.ext == nil {
		as.say(as.sys("error"))
		return store.Extension{}, false
	}
	e, err := as.s.st.GetExtension(as.ctx, as.ext.ID)
	if err != nil {
		as.say(as.sys("error"))
		return store.Extension{}, false
	}
	return e, true
}

// saveExtension stores e, writes the audit log and publishes the change.
func (as *appSession) saveExtension(e *store.Extension, what string) bool {
	s := as.s
	if err := s.st.UpdateExtension(as.ctx, e); err != nil {
		as.log.Error("save extension", "err", err)
		as.say(as.sys("error"))
		return false
	}
	_ = s.st.Audit(as.ctx, store.AuditEntry{Actor: "phone:" + e.Number, Action: "update", Entity: "extension", EntityID: e.Number, Details: what, RemoteAddr: as.source})
	s.PublishStatus(e.Number)
	if s.extChanged != nil {
		s.extChanged(context.Background(), e.ID)
	}
	as.log.Info("feature code", "ext", e.Number, "change", what)
	return true
}

// setForward switches a forwarding on (arg = target) or off (no arg, or
// the same target again, so that one phone key toggles it).
func (as *appSession) setForward(feature, arg string) {
	e, ok := as.ownExtension()
	if !ok {
		return
	}
	var field *string
	var key, what string
	switch feature {
	case store.FeatForwardAlways:
		field, key, what = &e.Forward.Always, "fwd_always", "forward.always"
	case store.FeatForwardNoAnswer:
		field, key, what = &e.Forward.NoAnswer, "fwd_noanswer", "forward.no_answer"
	default:
		field, key, what = &e.Forward.Busy, "fwd_busy", "forward.busy"
	}
	if arg == "" || arg == *field {
		*field = ""
		if as.saveExtension(&e, what+"=off") {
			as.say(as.sys(key+"_off"), media.Silence(300*time.Millisecond))
		}
		return
	}
	if arg == e.Number || !forwardTargetRE.MatchString(arg) {
		as.say(as.sys("invalid_target"))
		return
	}
	if _, code := as.s.resolve(as.ctx, arg, &e, false); code != 0 {
		as.say(as.sys("invalid_target"))
		return
	}
	*field = arg
	if e.Forward.NoAnswerSeconds == 0 {
		e.Forward.NoAnswerSeconds = 20
	}
	if as.saveExtension(&e, what+"="+arg) {
		as.say(as.sys(key+"_on"), media.Silence(300*time.Millisecond))
	}
}

// toggle switches do not disturb or the withheld number.
func (as *appSession) toggle(feature string) {
	e, ok := as.ownExtension()
	if !ok {
		return
	}
	var on bool
	var key, what string
	if feature == store.FeatDND {
		e.DND = !e.DND
		on, key, what = e.DND, "dnd", "dnd"
	} else {
		e.HideNumber = !e.HideNumber
		on, key, what = e.HideNumber, "hide", "hide_number"
	}
	state := "off"
	if on {
		state = "on"
	}
	if as.saveExtension(&e, what+"="+state) {
		as.say(as.sys(key+"_"+state), media.Silence(300*time.Millisecond))
	}
}

// noteInbound remembers the last outside caller that rang an extension
// (for blocking it with a feature code).
func (s *Server) noteInbound(ext, caller string) {
	if caller == "" {
		return
	}
	s.mu.Lock()
	s.lastInbound[ext] = caller
	s.mu.Unlock()
}

// blockLastCaller puts the last outside caller of the extension on the
// block list.
func (as *appSession) blockLastCaller() {
	e, ok := as.ownExtension()
	if !ok {
		return
	}
	s := as.s
	s.mu.Lock()
	caller := s.lastInbound[e.Number]
	s.mu.Unlock()
	if caller == "" {
		as.say(as.sys("no_caller"))
		return
	}
	b := store.BlockEntry{Pattern: caller, Action: store.BlockReject, Note: "*30 " + e.Number}
	if err := s.st.CreateBlockEntry(as.ctx, &b); err != nil && err != store.ErrConflict {
		as.log.Error("block caller", "err", err)
		as.say(as.sys("error"))
		return
	}
	_ = s.st.Audit(as.ctx, store.AuditEntry{Actor: "phone:" + e.Number, Action: "create", Entity: "blocklist", EntityID: caller, RemoteAddr: as.source})
	s.bus.Publish(events.BlocklistChanged, map[string]any{"pattern": caller})
	as.log.Info("caller blocked", "ext", e.Number, "caller", caller)
	as.say(as.sys("caller_blocked"), media.Silence(300*time.Millisecond))
}
