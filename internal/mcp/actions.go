package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"capypbx/internal/dialplan"
	"capypbx/internal/phonebook"
	"capypbx/internal/store"
)

// Kinds of changes.
const (
	kindDND              = "dnd"
	kindHideNumber       = "hide_number"
	kindForward          = "forward"
	kindBlock            = "block"
	kindUnblock          = "unblock"
	kindConferenceCreate = "conference_create"
	kindConferenceDelete = "conference_delete"
	kindExtensionCreate  = "extension_create"
	kindExtensionRename  = "extension_rename"
	kindExtensionDelete  = "extension_delete"
	kindTemplate         = "template"
	kindKeys             = "keys"
)

// harmless are the kinds an agent may carry out itself.
var harmless = []string{kindDND, kindHideNumber, kindForward, kindBlock, kindUnblock, kindConferenceCreate}

// action is what an agent wants to change. It is stored with a prepared
// change and carried out as it is after the approval.
type action struct {
	Kind     string            `json:"kind"`
	Number   string            `json:"number,omitempty"` // extension, room or blocked number
	Name     string            `json:"name,omitempty"`
	On       bool              `json:"on,omitempty"`
	ID       int64             `json:"id,omitempty"` // extension, room or block list entry; set by preview
	Template int64             `json:"template,omitempty"`
	Forward  map[string]string `json:"forward,omitempty"` // always, busy, no_answer, offline -> dialled number, "" = off
	Seconds  int               `json:"seconds,omitempty"`
	Outside  bool              `json:"outside,omitempty"` // forwards to an outside number that is not in the phonebook
	Keys     []store.BLFKey    `json:"keys,omitempty"`
}

// undo describes how to take a change back. New is the state the change left
// behind; if the current state differs, someone changed it since.
type undo struct {
	Op     string          `json:"op"` // patch, keys, unblock, block, delete_room
	ID     int64           `json:"id,omitempty"`
	Number string          `json:"number,omitempty"`
	Old    json.RawMessage `json:"old,omitempty"`
	New    json.RawMessage `json:"new,omitempty"`
}

type result struct {
	Vars  map[string]any
	Undo  *undo
	Reply map[string]any // extra answer for the agent, not stored
}

func (r result) undoJSON() string {
	if r.Undo == nil {
		return ""
	}
	b, _ := json.Marshal(r.Undo)
	return string(b)
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// fieldChange is one line "old value -> new value" for display.
type fieldChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

func vars(number, name string, ch ...fieldChange) map[string]any {
	if ch == nil {
		ch = []fieldChange{}
	}
	return map[string]any{"number": number, "name": name, "changes": ch}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// Shapes of the API, only what is needed here.
type apiExtension struct {
	ID         int64            `json:"id"`
	Number     string           `json:"number"`
	Name       string           `json:"name"`
	DND        bool             `json:"dnd"`
	HideNumber bool             `json:"hide_number"`
	Enabled    bool             `json:"enabled"`
	Forward    store.Forwarding `json:"forward"`
	TemplateID *int64           `json:"template_id"`
	Status     string           `json:"status"`
	Device     *struct {
		Model string `json:"model"`
	} `json:"device"`
}

func (e apiExtension) template() int64 {
	if e.TemplateID == nil {
		return 0
	}
	return *e.TemplateID
}

type apiRoom struct {
	ID         int64  `json:"id"`
	Number     string `json:"number"`
	Name       string `json:"name"`
	HasPIN     bool   `json:"has_pin"`
	MaxMembers int    `json:"max_members"`
	Members    []struct {
		Number string `json:"number"`
		Name   string `json:"name"`
	} `json:"members"`
}

type apiTemplate struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Model       string `json:"model"`
	Description string `json:"description"`
}

func (c client) extension(ctx context.Context, number string) (apiExtension, error) {
	var l []apiExtension
	if err := c.do(ctx, "GET", "/extensions", nil, &l); err != nil {
		return apiExtension{}, err
	}
	for _, e := range l {
		if e.Number == number {
			return e, nil
		}
	}
	return apiExtension{}, fmt.Errorf("there is no extension %q", number)
}

func (c client) room(ctx context.Context, number string) (apiRoom, error) {
	var l []apiRoom
	if err := c.do(ctx, "GET", "/conferences", nil, &l); err != nil {
		return apiRoom{}, err
	}
	for _, r := range l {
		if r.Number == number {
			return r, nil
		}
	}
	return apiRoom{}, fmt.Errorf("there is no conference room %q", number)
}

func (c client) blockEntry(ctx context.Context, id int64) (store.BlockEntry, error) {
	var l []store.BlockEntry
	if err := c.do(ctx, "GET", "/blocklist", nil, &l); err != nil {
		return store.BlockEntry{}, err
	}
	for _, b := range l {
		if b.ID == id {
			return b, nil
		}
	}
	return store.BlockEntry{}, fmt.Errorf("there is no block list entry %d", id)
}

func (c client) templateName(ctx context.Context, id int64) (string, error) {
	if id == 0 {
		return "", nil
	}
	var l []apiTemplate
	if err := c.do(ctx, "GET", "/provisioning/templates", nil, &l); err != nil {
		return "", err
	}
	for _, t := range l {
		if t.ID == id {
			return t.Name, nil
		}
	}
	return "", fmt.Errorf("there is no phone template %d", id)
}

func (c client) keys(ctx context.Context, extID int64) ([]store.BLFKey, error) {
	var l []store.BLFKey
	err := c.do(ctx, "GET", "/extensions/"+itoa(extID)+"/blf-keys", nil, &l)
	return l, err
}

var forwardFields = []string{"always", "busy", "no_answer", "offline"}

func forwardField(f *store.Forwarding, name string) *string {
	switch name {
	case "always":
		return &f.Always
	case "busy":
		return &f.Busy
	case "no_answer":
		return &f.NoAnswer
	case "offline":
		return &f.Offline
	}
	return nil
}

func mergeForward(f store.Forwarding, set map[string]string, seconds int) store.Forwarding {
	for k, v := range set {
		if p := forwardField(&f, k); p != nil {
			*p = v
		}
	}
	if seconds > 0 {
		f.NoAnswerSeconds = seconds
	}
	return f
}

func forwardChanges(o, n store.Forwarding) []fieldChange {
	var ch []fieldChange
	for _, k := range forwardFields {
		if a, b := *forwardField(&o, k), *forwardField(&n, k); a != b {
			ch = append(ch, fieldChange{k, a, b})
		}
	}
	if o.NoAnswerSeconds != n.NoAnswerSeconds {
		ch = append(ch, fieldChange{"no_answer_seconds", fmt.Sprint(o.NoAnswerSeconds), fmt.Sprint(n.NoAnswerSeconds)})
	}
	return ch
}

const keyRemove = "remove"

// mergeKeys puts the keys of an agent into the existing ones, by position.
func mergeKeys(old, set []store.BLFKey) []store.BLFKey {
	out := slices.Clone(old)
	for _, k := range set {
		out = slices.DeleteFunc(out, func(o store.BLFKey) bool { return o.Position == k.Position })
		if k.Type != keyRemove {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b store.BLFKey) int { return a.Position - b.Position })
	if out == nil {
		out = []store.BLFKey{}
	}
	return out
}

func keyText(keys []store.BLFKey, pos int) string {
	for _, k := range keys {
		if k.Position == pos {
			return strings.Join(strings.Fields(k.Type+" "+k.Value+" "+k.Label), " ")
		}
	}
	return ""
}

func keyChanges(o, n []store.BLFKey) []fieldChange {
	var ch []fieldChange
	for pos := 1; pos <= 100; pos++ {
		if a, b := keyText(o, pos), keyText(n, pos); a != b {
			ch = append(ch, fieldChange{fmt.Sprintf("key %d", pos), a, b})
		}
	}
	return ch
}

var errNothing = errors.New("nothing to change: this is already set")

var extNumberRE = regexp.MustCompile(`^[1-9][0-9]{1,5}$`)

// preview checks an action, notes the object it is about in act.ID and
// describes the change. It changes nothing.
func (s *Service) preview(ctx context.Context, c client, act *action) (map[string]any, error) {
	switch act.Kind {
	case kindBlock:
		return vars(act.Number, act.Name), nil
	case kindUnblock:
		b, err := c.blockEntry(ctx, act.ID)
		if err != nil {
			return nil, err
		}
		if strings.Contains(b.Pattern, "*") {
			return nil, errors.New("this entry blocks a whole range of numbers and can only be changed in the web UI")
		}
		return vars(b.Pattern, b.Note), nil
	case kindConferenceCreate:
		return vars(act.Number, act.Name), nil
	case kindConferenceDelete:
		r, err := c.room(ctx, act.Number)
		if err != nil {
			return nil, err
		}
		act.ID = r.ID
		return vars(r.Number, r.Name), nil
	case kindExtensionCreate:
		act.Name = strings.TrimSpace(act.Name)
		if act.Name == "" || len(act.Name) > 100 {
			return nil, errors.New("the name must have 1 to 100 characters")
		}
		if !extNumberRE.MatchString(act.Number) {
			return nil, errors.New("the number must have 2 to 6 digits and must not start with 0")
		}
		if owner, err := s.st.NumberOwner(ctx, act.Number); err != nil {
			return nil, err
		} else if owner != "" {
			return nil, fmt.Errorf("the number %s is already in use", act.Number)
		}
		return vars(act.Number, act.Name), nil
	}

	e, err := c.extension(ctx, act.Number)
	if err != nil {
		return nil, err
	}
	act.ID = e.ID
	switch act.Kind {
	case kindDND:
		if e.DND == act.On {
			return nil, errNothing
		}
		return vars(e.Number, e.Name, fieldChange{"dnd", onOff(e.DND), onOff(act.On)}), nil
	case kindHideNumber:
		if e.HideNumber == act.On {
			return nil, errNothing
		}
		return vars(e.Number, e.Name, fieldChange{"hide_number", onOff(e.HideNumber), onOff(act.On)}), nil
	case kindForward:
		ch := forwardChanges(e.Forward, mergeForward(e.Forward, act.Forward, act.Seconds))
		if len(ch) == 0 {
			return nil, errNothing
		}
		return vars(e.Number, e.Name, ch...), nil
	case kindExtensionRename:
		act.Name = strings.TrimSpace(act.Name)
		if act.Name == "" || len(act.Name) > 100 {
			return nil, errors.New("the name must have 1 to 100 characters")
		}
		if e.Name == act.Name {
			return nil, errNothing
		}
		return vars(e.Number, e.Name, fieldChange{"name", e.Name, act.Name}), nil
	case kindExtensionDelete:
		return vars(e.Number, e.Name), nil
	case kindTemplate:
		if e.template() == act.Template {
			return nil, errNothing
		}
		n, err := c.templateName(ctx, act.Template)
		if err != nil {
			return nil, err
		}
		o, _ := c.templateName(ctx, e.template())
		return vars(e.Number, e.Name, fieldChange{"template", o, n}), nil
	case kindKeys:
		old, err := c.keys(ctx, e.ID)
		if err != nil {
			return nil, err
		}
		ch := keyChanges(old, mergeKeys(old, act.Keys))
		if len(ch) == 0 {
			return nil, errNothing
		}
		return vars(e.Number, e.Name, ch...), nil
	}
	return nil, fmt.Errorf("unknown kind of change %q", act.Kind)
}

// execute carries an action out. The caller holds s.mu.
func (s *Service) execute(ctx context.Context, c client, act action) (result, error) {
	if c.level < levelApproved && (!slices.Contains(harmless, act.Kind) || act.Outside) {
		return result{}, errors.New("this change needs approval")
	}
	planned := act.ID
	v, err := s.preview(ctx, c, &act)
	if err != nil {
		return result{}, err
	}
	if planned != 0 && planned != act.ID {
		// The number belongs to something else than at the time of the request.
		return result{}, errors.New("the number has been given to someone else in the meantime")
	}
	res := result{Vars: v}
	path := "/extensions/" + itoa(act.ID)
	patch := func(o, n map[string]any) error {
		res.Undo = &undo{Op: "patch", ID: act.ID, Number: act.Number, Old: raw(o), New: raw(n)}
		return c.do(ctx, "PATCH", path, n, nil)
	}
	var e apiExtension
	switch act.Kind {
	case kindDND, kindHideNumber, kindForward, kindExtensionRename, kindTemplate:
		if e, err = c.extension(ctx, act.Number); err != nil {
			return res, err
		}
	}
	switch act.Kind {
	case kindDND:
		err = patch(map[string]any{"dnd": e.DND}, map[string]any{"dnd": act.On})
	case kindHideNumber:
		err = patch(map[string]any{"hide_number": e.HideNumber}, map[string]any{"hide_number": act.On})
	case kindForward:
		err = patch(map[string]any{"forward": e.Forward}, map[string]any{"forward": mergeForward(e.Forward, act.Forward, act.Seconds)})
	case kindExtensionRename:
		err = patch(map[string]any{"name": e.Name}, map[string]any{"name": act.Name})
	case kindTemplate:
		err = patch(map[string]any{"template_id": e.template()}, map[string]any{"template_id": act.Template})
	case kindKeys:
		var old []store.BLFKey
		if old, err = c.keys(ctx, act.ID); err != nil {
			return res, err
		}
		var got []store.BLFKey
		if err = c.do(ctx, "PUT", path+"/blf-keys", mergeKeys(old, act.Keys), &got); err != nil {
			return res, err
		}
		res.Undo = &undo{Op: "keys", ID: act.ID, Number: act.Number, Old: raw(old), New: raw(got)}
	case kindBlock:
		var b store.BlockEntry
		err = c.do(ctx, "POST", "/blocklist", map[string]any{"pattern": act.Number, "action": "reject", "note": act.Name}, &b)
		res.Vars = vars(b.Pattern, b.Note)
		res.Undo = &undo{Op: "unblock", ID: b.ID, Number: b.Pattern}
		res.Reply = map[string]any{"id": b.ID}
	case kindUnblock:
		var b store.BlockEntry
		if b, err = c.blockEntry(ctx, act.ID); err != nil {
			return res, err
		}
		old := map[string]any{"pattern": b.Pattern, "action": b.Action, "target_type": b.TargetType, "target": b.Target, "note": b.Note}
		if b.ExpiresAt != nil {
			old["expires_at"] = b.ExpiresAt
		}
		res.Undo = &undo{Op: "block", Old: raw(old)}
		err = c.do(ctx, "DELETE", "/blocklist/"+itoa(b.ID), nil, nil)
	case kindConferenceCreate:
		var pin string
		if act.Number, err = s.freeRoomNumber(ctx, act.Number); err != nil {
			return res, err
		}
		if act.On { // with a PIN
			pin = newPIN()
		}
		var r apiRoom
		err = c.do(ctx, "POST", "/conferences", map[string]any{"name": act.Name, "number": act.Number, "pin": pin}, &r)
		res.Vars = vars(r.Number, r.Name)
		res.Undo = &undo{Op: "delete_room", ID: r.ID, Number: r.Number}
		res.Reply = map[string]any{"number": r.Number}
		if pin != "" {
			res.Reply["pin"] = pin // the only time an agent gets to see it
		}
	case kindConferenceDelete:
		err = c.do(ctx, "DELETE", "/conferences/"+itoa(act.ID), nil, nil)
	case kindExtensionCreate:
		// The answer contains the phone's password, so it is not looked at.
		err = c.do(ctx, "POST", "/extensions", map[string]any{"number": act.Number, "name": act.Name}, nil)
	case kindExtensionDelete:
		err = c.do(ctx, "DELETE", path, nil, nil)
	default:
		err = fmt.Errorf("unknown kind of change %q", act.Kind)
	}
	return res, err
}

func (s *Service) freeRoomNumber(ctx context.Context, want string) (string, error) {
	if want != "" {
		return want, nil // the API checks it
	}
	for n := 850; n < 900; n++ {
		number := fmt.Sprint(n)
		owner, err := s.st.NumberOwner(ctx, number)
		if err != nil {
			return "", err
		}
		if owner == "" {
			return number, nil
		}
	}
	return "", errors.New("no free number between 850 and 899, please name one")
}

// takeBack restores the state before a change. The caller holds s.mu.
func (s *Service) takeBack(ctx context.Context, c client, u undo) error {
	switch u.Op {
	case "patch", "keys":
		e, err := c.extension(ctx, u.Number)
		if err != nil {
			return err
		}
		if e.ID != u.ID {
			return errChanged
		}
		if u.Op == "keys" {
			now, err := c.keys(ctx, u.ID)
			if err != nil {
				return err
			}
			if !sameJSON(raw(now), u.New) {
				return errChanged
			}
			return c.do(ctx, "PUT", "/extensions/"+itoa(u.ID)+"/blf-keys", u.Old, nil)
		}
		var set map[string]json.RawMessage
		if err := json.Unmarshal(u.New, &set); err != nil {
			return err
		}
		now := map[string]any{"dnd": e.DND, "hide_number": e.HideNumber, "forward": e.Forward, "name": e.Name, "template_id": e.template()}
		for k, v := range set {
			if !sameJSON(raw(now[k]), v) {
				return errChanged
			}
		}
		return c.do(ctx, "PATCH", "/extensions/"+itoa(u.ID), u.Old, nil)
	case "unblock":
		b, err := c.blockEntry(ctx, u.ID)
		if err != nil {
			return err
		}
		if b.Pattern != u.Number {
			return errChanged
		}
		return c.do(ctx, "DELETE", "/blocklist/"+itoa(u.ID), nil, nil)
	case "block":
		return c.do(ctx, "POST", "/blocklist", u.Old, nil)
	case "delete_room":
		r, err := c.room(ctx, u.Number)
		if err != nil {
			return err
		}
		if r.ID != u.ID {
			return errChanged
		}
		return c.do(ctx, "DELETE", "/conferences/"+itoa(u.ID), nil, nil)
	}
	return ErrNoUndo
}

func sameJSON(a, b []byte) bool {
	var x, y any
	da, db := json.NewDecoder(bytes.NewReader(a)), json.NewDecoder(bytes.NewReader(b))
	return da.Decode(&x) == nil && db.Decode(&y) == nil && reflect.DeepEqual(x, y)
}

var (
	contactRE = regexp.MustCompile(`^contact:([0-9]+):(phone|mobile|other)$`)
	outsideRE = regexp.MustCompile(`^\+[1-9][0-9]{5,14}$`)
	dialRE    = regexp.MustCompile(`^[0-9]{2,32}$`)
)

// target turns a forwarding target of an agent into the number to dial.
// outside means that it is an outside number that is not in the phonebook.
func (s *Service) target(ctx context.Context, c client, t string) (dial string, outside bool, err error) {
	t = strings.TrimSpace(t)
	if t == "" {
		return "", false, nil
	}
	var contacts []store.Contact
	if err := c.do(ctx, "GET", "/contacts", nil, &contacts); err != nil {
		return "", false, err
	}
	if m := contactRE.FindStringSubmatch(t); m != nil {
		for _, x := range contacts {
			if itoa(x.ID) != m[1] {
				continue
			}
			dial = s.dial.DialString(ctx, map[string]string{"phone": x.Phone, "mobile": x.Mobile, "other": x.Other}[m[2]])
			if phonebook.IsInternal(dial) {
				return s.internalTarget(ctx, dial)
			}
			if !dialRE.MatchString(dial) {
				return "", false, fmt.Errorf("%q has no number that calls can be forwarded to", t)
			}
			return dial, false, nil
		}
		return "", false, fmt.Errorf("there is no phonebook entry %q", t)
	}
	if strings.ContainsAny(t, "*#") {
		return "", false, errors.New("feature codes are not allowed as a forwarding target")
	}
	n := dialplan.Clean(t)
	if phonebook.IsInternal(n) {
		return s.internalTarget(ctx, n)
	}
	dial = s.dial.DialString(ctx, n)
	for _, x := range contacts {
		for _, p := range []string{x.Phone, x.Mobile, x.Other} {
			if p != "" && s.dial.DialString(ctx, p) == dial {
				return dial, false, nil
			}
		}
	}
	if !outsideRE.MatchString(n) {
		return "", false, errors.New("write outside numbers in international format, for example +49301234567")
	}
	return dial, true, nil
}

func (s *Service) internalTarget(ctx context.Context, n string) (string, bool, error) {
	owner, err := s.st.NumberOwner(ctx, n)
	if err != nil {
		return "", false, err
	}
	if owner == "" || strings.HasPrefix(owner, "park:") {
		return "", false, fmt.Errorf("nobody can be reached at the internal number %s", n)
	}
	return n, false, nil
}
