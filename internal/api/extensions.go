package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	"capypbx/internal/secret"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

// Extension is an extension with live status.
type Extension struct {
	ID            int64             `json:"id"`
	Number        string            `json:"number" example:"101"`
	Name          string            `json:"name" example:"Anna Smith"`
	Email         string            `json:"email" example:"anna@example.com"`
	Language      string            `json:"language" example:"de"`
	OutboundCID   string            `json:"outbound_cid" doc:"Outbound caller number (from stage 2)"`
	DND           bool              `json:"dnd" doc:"Do not disturb"`
	HideNumber    bool              `json:"hide_number" doc:"Withhold the caller number on outside calls"`
	Record        string            `json:"record" enum:"default,always,never" doc:"Call recording: default = global setting, always, never"`
	Enabled       bool              `json:"enabled"`
	Codecs        []string          `json:"codecs" doc:"Allowed codecs in order of preference"`
	Forward       store.Forwarding  `json:"forward" doc:"Forwarding"`
	TemplateID    *int64            `json:"template_id,omitempty" doc:"Named configuration template for all phones of the extension"`
	Status        string            `json:"status" enum:"offline,idle,ringing,busy,dnd"`
	Call          *sipcore.CallInfo `json:"call,omitempty"`
	Registrations []sipcore.Binding `json:"registrations"`
	Device        *Device           `json:"device,omitempty" doc:"Most recently registered phone"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// Device is a phone.
type Device struct {
	ID          int64      `json:"id"`
	ExtensionID *int64     `json:"extension_id,omitempty"`
	MAC         string     `json:"mac"`
	Model       string     `json:"model" example:"T46U"`
	Firmware    string     `json:"firmware" example:"108.86.0.20"`
	UserAgent   string     `json:"user_agent"`
	Transport   string     `json:"transport"`
	LastIP      string     `json:"last_ip"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
	Label       string     `json:"label" doc:"Free text, e.g. the room"`
	// provisioning
	ProvisionedAt *time.Time `json:"provisioned_at,omitempty" doc:"Last download of the configuration"`
	ProvisionIP   string     `json:"provision_ip,omitempty" doc:"Address of the last download"`
	Extension     string     `json:"extension,omitempty" doc:"Number of the assigned extension"`
	TemplateID    *int64     `json:"template_id,omitempty" doc:"Assigned named configuration template"`
}

func deviceOut(d store.Device) Device {
	return Device{ID: d.ID, ExtensionID: d.ExtensionID, MAC: d.MAC, Model: d.Model, Firmware: d.Firmware, UserAgent: d.UserAgent, Transport: d.Transport,
		LastIP: d.LastIP, LastSeenAt: d.LastSeenAt, Label: d.Label, TemplateID: d.TemplateID, ProvisionedAt: d.ProvisionedAt, ProvisionIP: d.ProvisionIP}
}

func (a *API) extOut(e store.Extension, devices []store.Device) Extension {
	si := a.SIP.Status(e.Number, e.DND)
	out := Extension{
		ID: e.ID, Number: e.Number, Name: e.Name, Email: e.Email, Language: e.Language, OutboundCID: e.OutboundCID,
		DND: e.DND, HideNumber: e.HideNumber, Record: e.Record, Enabled: e.Enabled, Codecs: e.Codecs, Forward: e.Forward, TemplateID: e.TemplateID, Status: si.Status, Call: si.Call,
		Registrations: a.SIP.Bindings(e.Number), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
	if out.Registrations == nil {
		out.Registrations = []sipcore.Binding{}
	}
	for _, d := range devices {
		if d.ExtensionID != nil && *d.ExtensionID == e.ID {
			if out.Device == nil || (d.LastSeenAt != nil && out.Device.LastSeenAt != nil && d.LastSeenAt.After(*out.Device.LastSeenAt)) {
				do := deviceOut(d)
				out.Device = &do
			}
		}
	}
	return out
}

type ExtensionListIn struct {
	Status string `query:"status" enum:"offline,idle,ringing,busy,dnd," doc:"Only extensions with this status"`
	Q      string `query:"q" doc:"Search in number and name"`
}

type ExtensionListOut struct{ Body []Extension }
type ExtensionOut struct{ Body Extension }

// ExtensionFields are the editable fields. number and name are required on create.
type ExtensionFields struct {
	Number      *string           `json:"number,omitempty" pattern:"^[1-9][0-9]{1,5}$" example:"101" doc:"2 to 6 digits, not starting with 0"`
	Name        *string           `json:"name,omitempty" minLength:"1" maxLength:"100" example:"Anna Smith"`
	Email       *string           `json:"email,omitempty" maxLength:"200"`
	Language    *string           `json:"language,omitempty" example:"de"`
	OutboundCID *string           `json:"outbound_cid,omitempty" maxLength:"32"`
	DND         *bool             `json:"dnd,omitempty"`
	HideNumber  *bool             `json:"hide_number,omitempty" doc:"Withhold the caller number on outside calls"`
	Record      *string           `json:"record,omitempty" enum:"default,always,never" doc:"Call recording: default = global setting, always, never"`
	Enabled     *bool             `json:"enabled,omitempty"`
	Codecs      []string          `json:"codecs,omitempty" example:"[\"g722\",\"pcma\",\"pcmu\",\"opus\"]"`
	Forward     *store.Forwarding `json:"forward,omitempty" doc:"Forwarding; the target is a dialable number, empty = off"`
	SIPPassword *string           `json:"sip_password,omitempty" minLength:"8" maxLength:"64" doc:"Leave empty to generate a secure password"`
	TemplateID  *int64            `json:"template_id,omitempty" minimum:"0" doc:"Named configuration template for every phone of the extension (follows the person to a new phone), 0 = none"`
}

type ExtensionCreateIn struct{ Body ExtensionFields }

type ExtensionUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body ExtensionFields
}

// SIPCredentials are the credentials for setting up a phone.
type SIPCredentials struct {
	Username string `json:"username" example:"101" doc:"Registration and auth name"`
	Password string `json:"password"`
	Realm    string `json:"realm"`
}

type ExtensionCreateOut struct {
	Body struct {
		Extension
		SIP SIPCredentials `json:"sip" doc:"Credentials for the phone"`
	}
}

type CredentialsOut struct{ Body SIPCredentials }

var forwardRE = regexp.MustCompile(`^\+?[0-9*#]{2,32}$`)

var emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// apply copies the set fields into e and validates them.
func (a *API) apply(ctx context.Context, e *store.Extension, f ExtensionFields) (newPassword string, err error) {
	if f.Number != nil {
		e.Number = *f.Number
	}
	if f.Name != nil {
		e.Name = strings.TrimSpace(*f.Name)
	}
	if f.Email != nil {
		e.Email = strings.TrimSpace(*f.Email)
		if e.Email != "" && !emailRE.MatchString(e.Email) {
			return "", a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_email")
		}
	}
	if f.Language != nil {
		if !a.I18n.Has(*f.Language) {
			return "", a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.unknown_language", "language", *f.Language)
		}
		e.Language = *f.Language
	}
	if f.OutboundCID != nil {
		e.OutboundCID = strings.TrimSpace(*f.OutboundCID)
	}
	if f.DND != nil {
		e.DND = *f.DND
	}
	if f.Record != nil {
		e.Record = *f.Record
	}
	if f.HideNumber != nil {
		e.HideNumber = *f.HideNumber
	}
	if f.Enabled != nil {
		e.Enabled = *f.Enabled
	}
	if f.Codecs != nil {
		c, err := sipcore.NormalizeCodecs(f.Codecs)
		if err != nil {
			return "", a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_codecs")
		}
		e.Codecs = c
	}
	if f.SIPPassword != nil {
		newPassword = *f.SIPPassword
	}
	if f.TemplateID != nil {
		if *f.TemplateID == 0 {
			e.TemplateID = nil
		} else {
			if _, err := a.Store.GetTemplate(ctx, *f.TemplateID); err != nil {
				return "", a.storeErr(ctx, err, "api.error.template_not_found")
			}
			id := *f.TemplateID
			e.TemplateID = &id
		}
	}
	if f.Forward != nil {
		fw := *f.Forward
		for _, p := range []*string{&fw.Always, &fw.Busy, &fw.NoAnswer, &fw.Offline} {
			*p = strings.TrimSpace(*p)
			if *p != "" && (*p == e.Number || !forwardRE.MatchString(*p)) {
				return "", a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_forward")
			}
		}
		if fw.NoAnswerSeconds == 0 {
			fw.NoAnswerSeconds = 20
		}
		e.Forward = fw
	}
	if f.Number != nil {
		if owner, err := a.Store.NumberOwner(ctx, e.Number); err == nil && owner != "" && owner != "extension:"+strconv.FormatInt(e.ID, 10) {
			return "", a.errorf(ctx, http.StatusConflict, "api.error.number_taken")
		}
	}
	if e.Name == "" {
		return "", a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.name_required")
	}
	if newPassword != "" || f.Number != nil {
		// Re-encrypt the password or recompute HA1 (depends on the number).
		pw := newPassword
		if pw == "" && e.SIPPasswordEnc != "" {
			if pw, err = a.Secret.Open(e.SIPPasswordEnc); err != nil {
				return "", a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
			}
		}
		if pw != "" {
			if e.SIPPasswordEnc, err = a.Secret.Seal(pw); err != nil {
				return "", err
			}
			e.SIPHA1 = sipcore.HA1(e.Number, a.Realm, pw)
		}
	}
	return newPassword, nil
}

func (a *API) registerExtensions() {
	huma.Register(a.huma, op(http.MethodGet, "/extensions", "list-extensions", "Extensions with live status", "Extensions", "read"),
		func(ctx context.Context, in *ExtensionListIn) (*ExtensionListOut, error) {
			exts, err := a.Store.ListExtensions(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			devs, _ := a.Store.ListDevices(ctx)
			out := &ExtensionListOut{Body: []Extension{}}
			q := strings.ToLower(strings.TrimSpace(in.Q))
			for _, e := range exts {
				x := a.extOut(e, devs)
				if in.Status != "" && x.Status != in.Status {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(x.Number+" "+x.Name), q) {
					continue
				}
				out.Body = append(out.Body, x)
			}
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/extensions/{id}", "get-extension", "Get an extension", "Extensions", "read"),
		func(ctx context.Context, in *IDPath) (*ExtensionOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			devs, _ := a.Store.ListDevices(ctx)
			return &ExtensionOut{Body: a.extOut(e, devs)}, nil
		})

	create := op(http.MethodPost, "/extensions", "create-extension", "Create extension", "Extensions", "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create,
		func(ctx context.Context, in *ExtensionCreateIn) (*ExtensionCreateOut, error) {
			if in.Body.Number == nil || in.Body.Name == nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.number_name_required")
			}
			e := store.Extension{Language: a.DefaultLang, Enabled: true, Codecs: sipcore.KnownCodecs}
			if in.Body.SIPPassword == nil || *in.Body.SIPPassword == "" {
				pw := secret.RandomPassword(16)
				in.Body.SIPPassword = &pw
			}
			pw, err := a.apply(ctx, &e, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.CreateExtension(ctx, &e); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "extension", e.Number, e.Name)
			a.Log.Info("extension created", "number", e.Number)
			devs, _ := a.Store.ListDevices(ctx)
			out := &ExtensionCreateOut{}
			out.Body.Extension = a.extOut(e, devs)
			out.Body.SIP = SIPCredentials{Username: e.Number, Password: pw, Realm: a.Realm}
			a.Bus.Publish(events.ExtensionChanged, out.Body.Extension)
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodPatch, "/extensions/{id}", "update-extension", "Update extension (only fields sent)", "Extensions", "admin"),
		func(ctx context.Context, in *ExtensionUpdateIn) (*ExtensionOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			oldNumber := e.Number
			if _, err := a.apply(ctx, &e, in.Body); err != nil {
				return nil, err
			}
			if err := a.Store.UpdateExtension(ctx, &e); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			if oldNumber != e.Number {
				a.SIP.Unregister(oldNumber)
			}
			a.audit(ctx, "update", "extension", e.Number, changedFields(in.Body))
			if in.Body.TemplateID != nil {
				a.resyncExtension(ctx, e.ID)
			}
			a.SIP.PublishStatus(e.Number)
			devs, _ := a.Store.ListDevices(ctx)
			x := a.extOut(e, devs)
			a.Bus.Publish(events.ExtensionChanged, x)
			return &ExtensionOut{Body: x}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/extensions/{id}", "delete-extension", "Delete extension", "Extensions", "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			if err := a.Store.DeleteExtension(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			a.SIP.Unregister(e.Number)
			a.audit(ctx, "delete", "extension", e.Number, e.Name)
			a.Bus.Publish(events.ExtensionDeleted, map[string]any{"id": e.ID, "number": e.Number})
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/extensions/{id}/sip-credentials", "get-sip-credentials", "SIP credentials for setting up the phone", "Extensions", "admin"),
		func(ctx context.Context, in *IDPath) (*CredentialsOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			pw, err := a.Secret.Open(e.SIPPasswordEnc)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
			}
			a.audit(ctx, "read", "sip_credentials", e.Number, "")
			return &CredentialsOut{Body: SIPCredentials{Username: e.Number, Password: pw, Realm: a.Realm}}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/extensions/{id}/sip-password", "regenerate-sip-password", "Generate new SIP password", "Extensions", "admin"),
		func(ctx context.Context, in *IDPath) (*CredentialsOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			pw := secret.RandomPassword(16)
			if _, err := a.apply(ctx, &e, ExtensionFields{SIPPassword: &pw}); err != nil {
				return nil, err
			}
			if err := a.Store.UpdateExtension(ctx, &e); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "sip_password", e.Number, "")
			return &CredentialsOut{Body: SIPCredentials{Username: e.Number, Password: pw, Realm: a.Realm}}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/registrations", "list-registrations", "Active SIP registrations", "Devices", "read"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []sipcore.Binding }, error) {
			b := a.SIP.Bindings("")
			if b == nil {
				b = []sipcore.Binding{}
			}
			return &struct{ Body []sipcore.Binding }{Body: b}, nil
		})
}

func changedFields(f ExtensionFields) string {
	var parts []string
	add := func(name string, set bool) {
		if set {
			parts = append(parts, name)
		}
	}
	add("number", f.Number != nil)
	add("name", f.Name != nil)
	add("email", f.Email != nil)
	add("language", f.Language != nil)
	add("outbound_cid", f.OutboundCID != nil)
	add("dnd", f.DND != nil)
	add("forward", f.Forward != nil)
	add("hide_number", f.HideNumber != nil)
	add("record", f.Record != nil)
	add("enabled", f.Enabled != nil)
	add("codecs", f.Codecs != nil)
	add("sip_password", f.SIPPassword != nil)
	add("template_id", f.TemplateID != nil)
	return strings.Join(parts, ",")
}

// extensionChangedByPhone publishes an extension that a feature code changed
// and lets its phones reload keys that show the state.
func (a *API) extensionChangedByPhone(ctx context.Context, id int64) {
	e, err := a.Store.GetExtension(ctx, id)
	if err != nil {
		return
	}
	devs, _ := a.Store.ListDevices(ctx)
	a.Bus.Publish(events.ExtensionChanged, a.extOut(e, devs))
}
