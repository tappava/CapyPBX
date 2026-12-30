package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Ban is a ban.
type Ban struct {
	ID          int64      `json:"id"`
	IP          string     `json:"ip" example:"203.0.113.7"`
	Scope       string     `json:"scope" enum:"sip,web,api,voicemail,manual" doc:"Area in which the failed attempts happened"`
	Reason      string     `json:"reason"`
	Attempts    int        `json:"attempts"`
	Strikes     int        `json:"strikes" doc:"How often this IP has been banned already"`
	Permanent   bool       `json:"permanent"`
	Active      bool       `json:"active"`
	BannedUntil *time.Time `json:"banned_until,omitempty"`
	LiftedAt    *time.Time `json:"lifted_at,omitempty"`
	LiftedBy    string     `json:"lifted_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func banOut(b store.Ban) Ban {
	active := b.LiftedAt == nil && (b.Permanent || (b.BannedUntil != nil && b.BannedUntil.After(time.Now())))
	return Ban{ID: b.ID, IP: b.IP, Scope: b.Scope, Reason: b.Reason, Attempts: b.Attempts, Strikes: b.Strikes, Permanent: b.Permanent,
		Active: active, BannedUntil: b.BannedUntil, LiftedAt: b.LiftedAt, LiftedBy: b.LiftedBy, CreatedAt: b.CreatedAt}
}

type BanListIn struct {
	All   bool `query:"all" doc:"Also expired and lifted bans"`
	Limit int  `query:"limit" default:"200" minimum:"1" maximum:"1000"`
}

type BanListOut struct{ Body []Ban }

type BanCreateIn struct {
	Body struct {
		IP     string `json:"ip" example:"203.0.113.7"`
		Reason string `json:"reason" maxLength:"200"`
	}
}

type IPPath struct {
	IP string `path:"ip" example:"203.0.113.7"`
}

type AllowListOut struct{ Body []store.AllowEntry }

type AllowCreateIn struct {
	Body struct {
		CIDR string `json:"cidr" example:"192.168.1.0/24" doc:"Network or single IP"`
		Note string `json:"note" maxLength:"200" example:"Office LAN"`
	}
}

type RulesOut struct{ Body []store.BanRule }

type RuleUpdateIn struct {
	Scope string `path:"scope" enum:"sip,web,api,voicemail"`
	Body  struct {
		MaxAttempts   int  `json:"max_attempts" minimum:"1" maximum:"100"`
		WindowSeconds int  `json:"window_seconds" minimum:"10" maximum:"86400"`
		BanSeconds    int  `json:"ban_seconds" minimum:"60" maximum:"2592000"`
		MaxBanSeconds int  `json:"max_ban_seconds" minimum:"60" maximum:"31536000"`
		Enabled       bool `json:"enabled"`
	}
}

func (a *API) registerSecurity() {
	huma.Register(a.huma, op(http.MethodGet, "/security/bans", "list-bans", "Banned IP addresses", "Security", "read"),
		func(ctx context.Context, in *BanListIn) (*BanListOut, error) {
			var bans []store.Ban
			var err error
			if in.All {
				bans, err = a.Store.RecentBans(ctx, in.Limit)
			} else {
				bans, err = a.Store.ActiveBans(ctx)
			}
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := &BanListOut{Body: []Ban{}}
			for _, b := range bans {
				out.Body = append(out.Body, banOut(b))
			}
			return out, nil
		})

	create := op(http.MethodPost, "/security/bans", "create-ban", "Ban an IP permanently by hand", "Security", "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create,
		func(ctx context.Context, in *BanCreateIn) (*struct{ Body Ban }, error) {
			if a.Guard.Allowed(in.Body.IP) {
				return nil, a.errorf(ctx, http.StatusConflict, "api.error.ip_on_allowlist")
			}
			b, err := a.Guard.BanManual(ctx, in.Body.IP, in.Body.Reason)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_ip")
			}
			a.audit(ctx, "create", "ban", b.IP, in.Body.Reason)
			return &struct{ Body Ban }{Body: banOut(b)}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/security/bans/{ip}", "unban-ip", "Lift the ban on an IP", "Security", "admin"),
		func(ctx context.Context, in *IPPath) (*Empty, error) {
			if _, err := security.ParseNet(in.IP); err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_ip")
			}
			if err := a.Guard.Unban(ctx, in.IP, actor(ctx)); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "delete", "ban", in.IP, "")
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/security/bans/{id}/permanent", "make-ban-permanent", "Make ban permanent", "Security", "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Guard.BanPermanent(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.ban_not_found")
			}
			a.audit(ctx, "update", "ban", strconv.FormatInt(in.ID, 10), "permanent")
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/security/allowlist", "list-allowlist", "Allowlist (never banned)", "Security", "read"),
		func(ctx context.Context, _ *struct{}) (*AllowListOut, error) {
			l, err := a.Store.ListAllow(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &AllowListOut{Body: l}, nil
		})

	acreate := op(http.MethodPost, "/security/allowlist", "add-allowlist", "Add network to the allowlist", "Security", "admin")
	acreate.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, acreate,
		func(ctx context.Context, in *AllowCreateIn) (*struct{ Body store.AllowEntry }, error) {
			p, err := security.ParseNet(in.Body.CIDR)
			if err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_cidr")
			}
			e := store.AllowEntry{CIDR: p.String(), Note: in.Body.Note}
			if err := a.Store.AddAllow(ctx, &e); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			_ = a.Guard.Reload(ctx)
			a.audit(ctx, "create", "allowlist", e.CIDR, e.Note)
			return &struct{ Body store.AllowEntry }{Body: e}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/security/allowlist/{id}", "delete-allowlist", "Remove network from the allowlist", "Security", "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteAllow(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.allow_not_found")
			}
			_ = a.Guard.Reload(ctx)
			a.audit(ctx, "delete", "allowlist", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/security/rules", "list-ban-rules", "Fail2ban rules per area", "Security", "read"),
		func(ctx context.Context, _ *struct{}) (*RulesOut, error) {
			r, err := a.Store.ListBanRules(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &RulesOut{Body: r}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/security/rules/{scope}", "update-ban-rule", "Change fail2ban rule", "Security", "admin"),
		func(ctx context.Context, in *RuleUpdateIn) (*Empty, error) {
			r := store.BanRule{Scope: in.Scope, MaxAttempts: in.Body.MaxAttempts, WindowSeconds: in.Body.WindowSeconds,
				BanSeconds: in.Body.BanSeconds, MaxBanSeconds: in.Body.MaxBanSeconds, Enabled: in.Body.Enabled}
			if r.MaxBanSeconds < r.BanSeconds {
				r.MaxBanSeconds = r.BanSeconds
			}
			if err := a.Store.UpdateBanRule(ctx, r); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			_ = a.Guard.Reload(ctx)
			a.audit(ctx, "update", "ban_rule", in.Scope, "")
			return &Empty{}, nil
		})
}
