package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/auth"
	"capypbx/internal/mail"
	"capypbx/internal/store"
)

var pinRE = regexp.MustCompile(`^[0-9]{4,12}$`)

// MailboxFields describes a voicemail box.
type MailboxFields struct {
	Extension        string `json:"extension,omitempty" required:"false" example:"101" doc:"Belongs to this extension (number). Empty = standalone mailbox with its own number"`
	Number           string `json:"number,omitempty" required:"false" example:"800" doc:"Standalone mailbox only: directly dialable number"`
	Name             string `json:"name,omitempty" required:"false" maxLength:"100"`
	Enabled          bool   `json:"enabled" required:"false"`
	Email            string `json:"email,omitempty" required:"false" format:"email"`
	AttachAudio      bool   `json:"attach_audio" required:"false"`
	DeleteAfterEmail bool   `json:"delete_after_email" required:"false"`
	GreetingPromptID *int64 `json:"greeting_prompt_id,omitempty" required:"false"`
	MaxSeconds       int    `json:"max_seconds,omitempty" required:"false" minimum:"10" maximum:"600" default:"120"`
	PIN              string `json:"pin,omitempty" required:"false" doc:"4–12 digits for checking via *97 (write only; stored hashed)"`
}

type MailboxListOut struct{ Body []store.Mailbox }
type MailboxOut struct{ Body store.Mailbox }
type MailboxCreateIn struct{ Body MailboxFields }
type MailboxUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body MailboxFields
}

type VoicemailListIn struct {
	MailboxID int64 `query:"mailbox_id" doc:"Only this mailbox (0 = all)"`
}
type VoicemailListOut struct{ Body []store.Voicemail }
type VoicemailPatchIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		Read bool `json:"read"`
	}
}

// MailSettingsBody are the SMTP settings (password write only).
type MailSettingsBody struct {
	mail.Settings
	HasPassword bool `json:"has_password" readOnly:"true"`
}
type MailSettingsOut struct{ Body MailSettingsBody }
type MailSettingsIn struct {
	Body struct {
		Host     string  `json:"host" required:"false" maxLength:"200"`
		Port     int     `json:"port,omitempty" required:"false" minimum:"0" maximum:"65535"`
		Security string  `json:"security,omitempty" required:"false" enum:"none,starttls,tls" default:"starttls"`
		Username string  `json:"username,omitempty" required:"false"`
		Password *string `json:"password,omitempty" required:"false" doc:"Omit = unchanged, empty = delete"`
		From     string  `json:"from,omitempty" required:"false" format:"email"`
	}
}
type MailTestIn struct {
	Body struct {
		To string `json:"to" format:"email"`
	}
}

func (a *API) mailboxFrom(ctx context.Context, id int64, f MailboxFields) (store.Mailbox, error) {
	m := store.Mailbox{ID: id, Name: strings.TrimSpace(f.Name), Enabled: f.Enabled, Email: strings.TrimSpace(f.Email), AttachAudio: f.AttachAudio,
		DeleteAfterEmail: f.DeleteAfterEmail, GreetingPromptID: f.GreetingPromptID, MaxSeconds: f.MaxSeconds}
	if m.MaxSeconds == 0 {
		m.MaxSeconds = 120
	}
	if m.GreetingPromptID != nil && *m.GreetingPromptID != 0 {
		if _, err := a.Store.GetPrompt(ctx, *m.GreetingPromptID); err != nil {
			return m, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
		}
	}
	if f.PIN != "" && !pinRE.MatchString(f.PIN) {
		return m, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_pin")
	}
	if id != 0 {
		old, err := a.Store.GetMailbox(ctx, id)
		if err != nil {
			return m, a.storeErr(ctx, err, "api.error.mailbox_not_found")
		}
		m.ExtensionID, m.Number, m.PINHash = old.ExtensionID, old.Number, old.PINHash
		if old.ExtensionID == nil && strings.TrimSpace(f.Number) != "" {
			m.Number = strings.TrimSpace(f.Number)
		}
	} else if ext := strings.TrimSpace(f.Extension); ext != "" {
		e, err := a.Store.GetExtensionByNumber(ctx, ext)
		if err != nil {
			return m, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", ext)
		}
		m.ExtensionID, m.Number = &e.ID, e.Number
		if m.Name == "" {
			m.Name = e.Name
		}
		if m.Email == "" {
			m.Email = e.Email
		}
	} else {
		m.Number = strings.TrimSpace(f.Number)
		if m.Number == "" {
			return m, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.number_required")
		}
	}
	if m.ExtensionID == nil {
		if err := a.checkNumber(ctx, m.Number, "voicemail:"+strconv.FormatInt(id, 10)); err != nil {
			return m, err
		}
	}
	return m, nil
}

func (a *API) setPIN(ctx context.Context, id int64, pin string) error {
	if pin == "" {
		return nil
	}
	h, err := auth.HashPassword(pin)
	if err != nil {
		return a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
	}
	return a.Store.SetMailboxPIN(ctx, id, h)
}

func (a *API) mailSettings(ctx context.Context) MailSettingsBody {
	get := func(k string) string { v, _ := a.Store.GetSetting(ctx, "mail."+k, ""); return v }
	port, _ := strconv.Atoi(get("port"))
	s := mail.Settings{Host: get("host"), Port: port, Security: get("security"), Username: get("username"), From: get("from")}
	if s.Security == "" {
		s.Security = "starttls"
	}
	pw := get("password")
	if pw != "" && a.Secret != nil {
		s.Password, _ = a.Secret.Open(pw)
	}
	return MailSettingsBody{Settings: s, HasPassword: pw != ""}
}

func (a *API) registerVoicemail() {
	const tag = "Voicemail"
	huma.Register(a.huma, op(http.MethodGet, "/mailboxes", "list-mailboxes", "Voicemail boxes with number of new messages", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*MailboxListOut, error) {
			list, err := a.Store.ListMailboxes(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &MailboxListOut{Body: list}, nil
		})
	mc := op(http.MethodPost, "/mailboxes", "create-mailbox", "Create voicemail box", tag, "admin")
	mc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, mc, func(ctx context.Context, in *MailboxCreateIn) (*MailboxOut, error) {
		m, err := a.mailboxFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveMailbox(ctx, &m); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		if err := a.setPIN(ctx, m.ID, in.Body.PIN); err != nil {
			return nil, err
		}
		a.audit(ctx, "create", "mailbox", strconv.FormatInt(m.ID, 10), m.Number)
		a.SIP.VoicemailChanged(ctx, m.ID)
		m, _ = a.Store.GetMailbox(ctx, m.ID)
		return &MailboxOut{Body: m}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/mailboxes/{id}", "update-mailbox", "Update voicemail box", tag, "admin"),
		func(ctx context.Context, in *MailboxUpdateIn) (*MailboxOut, error) {
			m, err := a.mailboxFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveMailbox(ctx, &m); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.mailbox_not_found")
			}
			if err := a.setPIN(ctx, m.ID, in.Body.PIN); err != nil {
				return nil, err
			}
			a.audit(ctx, "update", "mailbox", strconv.FormatInt(m.ID, 10), m.Number)
			m, _ = a.Store.GetMailbox(ctx, m.ID)
			return &MailboxOut{Body: m}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/mailboxes/{id}", "delete-mailbox", "Delete voicemail box with all messages", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.refUsed(ctx, "voicemail", in.ID); err != nil {
				return nil, err
			}
			m, err := a.Store.GetMailbox(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.mailbox_not_found")
			}
			if err := a.Store.DeleteMailbox(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.mailbox_not_found")
			}
			a.audit(ctx, "delete", "mailbox", strconv.FormatInt(in.ID, 10), m.Number)
			if m.ExtensionID != nil {
				go a.SIP.SendMWI(m.Number)
			}
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/voicemails", "list-voicemails", "Messages (new first)", tag, "read"),
		func(ctx context.Context, in *VoicemailListIn) (*VoicemailListOut, error) {
			list, err := a.Store.ListVoicemails(ctx, in.MailboxID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &VoicemailListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/voicemails/{id}/audio", "get-voicemail-audio", "Listen to message (WAV)", tag, "calls"),
		func(ctx context.Context, in *IDPath) (*AudioOut, error) {
			v, wav, err := a.Store.GetVoicemail(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.voicemail_not_found")
			}
			return wavOut("nachricht-"+strconv.FormatInt(v.ID, 10), wav), nil
		})
	huma.Register(a.huma, op(http.MethodPatch, "/voicemails/{id}", "mark-voicemail", "Mark message as read/unread", tag, "calls"),
		func(ctx context.Context, in *VoicemailPatchIn) (*Empty, error) {
			v, _, err := a.Store.GetVoicemail(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.voicemail_not_found")
			}
			read := in.Body.Read
			if err := a.Store.MarkVoicemail(ctx, in.ID, &read, nil); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.SIP.VoicemailChanged(ctx, v.MailboxID)
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/voicemails/{id}", "delete-voicemail", "Delete message", tag, "calls"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			v, _, err := a.Store.GetVoicemail(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.voicemail_not_found")
			}
			if err := a.Store.DeleteVoicemail(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "delete", "voicemail", strconv.FormatInt(in.ID, 10), "")
			a.SIP.VoicemailChanged(ctx, v.MailboxID)
			return &Empty{}, nil
		})

	const mtag = "System"
	huma.Register(a.huma, op(http.MethodGet, "/settings/mail", "get-mail-settings", "Mail server for emails (e.g. voicemail)", mtag, "admin"),
		func(ctx context.Context, _ *struct{}) (*MailSettingsOut, error) {
			return &MailSettingsOut{Body: a.mailSettings(ctx)}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/settings/mail", "set-mail-settings", "Configure mail server", mtag, "admin"),
		func(ctx context.Context, in *MailSettingsIn) (*MailSettingsOut, error) {
			b := in.Body
			sec := b.Security
			if sec == "" {
				sec = "starttls"
			}
			vals := map[string]string{"host": strings.TrimSpace(b.Host), "port": "", "security": sec, "username": strings.TrimSpace(b.Username), "from": strings.TrimSpace(b.From)}
			if b.Port != 0 {
				vals["port"] = strconv.Itoa(b.Port)
			}
			if b.Password != nil {
				vals["password"] = ""
				if *b.Password != "" {
					enc, err := a.Secret.Seal(*b.Password)
					if err != nil {
						return nil, a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
					}
					vals["password"] = enc
				}
			}
			for k, v := range vals {
				if err := a.Store.SetSetting(ctx, "mail."+k, v); err != nil {
					return nil, a.storeErr(ctx, err, "")
				}
			}
			a.audit(ctx, "update", "mail_settings", "", vals["host"])
			return &MailSettingsOut{Body: a.mailSettings(ctx)}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/settings/mail/test", "test-mail-settings", "Send test email", mtag, "admin"),
		func(ctx context.Context, in *MailTestIn) (*Empty, error) {
			s := a.mailSettings(ctx).Settings
			if !s.Configured() {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.mail_not_configured")
			}
			err := mail.Send(ctx, s, mail.Message{To: []string{in.Body.To}, Subject: a.I18n.T(lang(ctx), "mail.test.subject"), Body: a.I18n.T(lang(ctx), "mail.test.body")})
			if err != nil {
				return nil, a.errorf(ctx, http.StatusBadGateway, "api.error.mail_failed", "error", err.Error())
			}
			return &Empty{}, nil
		})
}
