package api

import (
	"capypbx/internal/holidays"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/dialplan"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

// --- trunks ---

// Trunk is a SIP account with a provider, with live status.
type Trunk struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name" example:"Telekom"`
	Host           string              `json:"host" example:"tel.t-online.de" doc:"Provider server"`
	Port           int                 `json:"port" example:"5060"`
	Transport      string              `json:"transport" enum:"udp,tcp,tls"`
	Username       string              `json:"username" doc:"Registration name, often the phone number"`
	AuthUsername   string              `json:"auth_username" doc:"Auth name, if different"`
	HasPassword    bool                `json:"has_password"`
	FromDomain     string              `json:"from_domain" doc:"Domain in the From header; empty = host"`
	Register       bool                `json:"register" doc:"Register with the provider (otherwise fixed by IP)"`
	RegisterExpiry int                 `json:"register_expiry" doc:"Seconds"`
	Channels       int                 `json:"channels" doc:"Maximum concurrent calls, 0 = unlimited"`
	BaseNumber     string              `json:"base_number" example:"4930123456" doc:"Base number of a PBX trunk line (without extension)"`
	DefaultCID     string              `json:"default_cid" doc:"Outbound caller number when the extension has none"`
	CountryCode    string              `json:"country_code" example:"49"`
	AreaCode       string              `json:"area_code" example:"30" doc:"Area code without 0, for local calls without area code"`
	NumberFormat   string              `json:"number_format" enum:"e164,e164_noplus,national" doc:"Format of the dialed number sent to the provider"`
	CIDPrefix      string              `json:"cid_prefix" doc:"Prepended to incoming caller numbers (trunk prefix for call back)"`
	Enabled        bool                `json:"enabled"`
	Codecs         []string            `json:"codecs"`
	Status         sipcore.TrunkStatus `json:"status"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

func (a *API) trunkOut(t store.Trunk, statuses map[int64]sipcore.TrunkStatus) Trunk {
	st, ok := statuses[t.ID]
	if !ok {
		st = sipcore.TrunkStatus{ID: t.ID, Name: t.Name, State: sipcore.InitialTrunkState(t), Channels: t.Channels, Addresses: []string{}}
	}
	codecs := t.Codecs
	if codecs == nil {
		codecs = []string{}
	}
	return Trunk{ID: t.ID, Name: t.Name, Host: t.Host, Port: t.Port, Transport: t.Transport, Username: t.Username, AuthUsername: t.AuthUsername,
		HasPassword: t.PasswordEnc != "", FromDomain: t.FromDomain, Register: t.Register, RegisterExpiry: t.RegisterExpiry, Channels: t.Channels,
		BaseNumber: t.BaseNumber, DefaultCID: t.DefaultCID, CountryCode: t.CountryCode, AreaCode: t.AreaCode, NumberFormat: t.NumberFormat,
		CIDPrefix: t.CIDPrefix, Enabled: t.Enabled, Codecs: codecs, Status: st, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

// TrunkFields are the editable fields. name and host are required on create.
type TrunkFields struct {
	Name           *string  `json:"name,omitempty" minLength:"1" maxLength:"100"`
	Host           *string  `json:"host,omitempty" minLength:"1" maxLength:"200"`
	Port           *int     `json:"port,omitempty" minimum:"1" maximum:"65535"`
	Transport      *string  `json:"transport,omitempty" enum:"udp,tcp,tls"`
	Username       *string  `json:"username,omitempty" maxLength:"100"`
	AuthUsername   *string  `json:"auth_username,omitempty" maxLength:"100"`
	Password       *string  `json:"password,omitempty" maxLength:"200" doc:"Stored encrypted and never returned"`
	FromDomain     *string  `json:"from_domain,omitempty" maxLength:"200"`
	Register       *bool    `json:"register,omitempty"`
	RegisterExpiry *int     `json:"register_expiry,omitempty" minimum:"60" maximum:"7200"`
	Channels       *int     `json:"channels,omitempty" minimum:"0" maximum:"1000"`
	BaseNumber     *string  `json:"base_number,omitempty" maxLength:"32"`
	DefaultCID     *string  `json:"default_cid,omitempty" maxLength:"32"`
	CountryCode    *string  `json:"country_code,omitempty" pattern:"^[0-9]{1,3}$"`
	AreaCode       *string  `json:"area_code,omitempty" pattern:"^[0-9]{0,6}$"`
	NumberFormat   *string  `json:"number_format,omitempty" enum:"e164,e164_noplus,national"`
	CIDPrefix      *string  `json:"cid_prefix,omitempty" pattern:"^[0-9]{0,4}$"`
	Enabled        *bool    `json:"enabled,omitempty"`
	Codecs         []string `json:"codecs,omitempty"`
}

func setS(dst *string, v *string) {
	if v != nil {
		*dst = strings.TrimSpace(*v)
	}
}

func (a *API) applyTrunk(ctx context.Context, t *store.Trunk, f TrunkFields) error {
	setS(&t.Name, f.Name)
	setS(&t.Host, f.Host)
	setS(&t.Transport, f.Transport)
	setS(&t.Username, f.Username)
	setS(&t.AuthUsername, f.AuthUsername)
	setS(&t.FromDomain, f.FromDomain)
	setS(&t.BaseNumber, f.BaseNumber)
	setS(&t.DefaultCID, f.DefaultCID)
	setS(&t.CountryCode, f.CountryCode)
	setS(&t.AreaCode, f.AreaCode)
	setS(&t.NumberFormat, f.NumberFormat)
	setS(&t.CIDPrefix, f.CIDPrefix)
	if f.Port != nil {
		t.Port = *f.Port
	}
	if f.Register != nil {
		t.Register = *f.Register
	}
	if f.RegisterExpiry != nil {
		t.RegisterExpiry = *f.RegisterExpiry
	}
	if f.Channels != nil {
		t.Channels = *f.Channels
	}
	if f.Enabled != nil {
		t.Enabled = *f.Enabled
	}
	if f.Password != nil {
		if *f.Password == "" {
			t.PasswordEnc = ""
		} else {
			enc, err := a.Secret.Seal(*f.Password)
			if err != nil {
				return err
			}
			t.PasswordEnc = enc
		}
	}
	if f.Codecs != nil {
		c, err := sipcore.NormalizeCodecs(f.Codecs)
		if err != nil {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_codecs")
		}
		t.Codecs = c
	}
	t.BaseNumber = dialplan.Clean(t.BaseNumber)
	t.DefaultCID = dialplan.Clean(t.DefaultCID)
	if t.Name == "" || t.Host == "" {
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.trunk_name_host_required")
	}
	return nil
}

type TrunkListOut struct{ Body []Trunk }
type TrunkOut struct{ Body Trunk }
type TrunkCreateIn struct{ Body TrunkFields }
type TrunkUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body TrunkFields
}

// --- routes ---

// OutboundRouteFields describes an outbound route.
type OutboundRouteFields struct {
	Name            string `json:"name" minLength:"1" maxLength:"100" example:"Outside line"`
	Prefix          string `json:"prefix" pattern:"^[0-9*#]{1,8}$" example:"0" doc:"Prefix the user dials before the number"`
	StripPrefix     bool   `json:"strip_prefix" default:"true" required:"false" doc:"Remove the prefix before dialing on"`
	TrunkID         int64  `json:"trunk_id" minimum:"1"`
	FallbackTrunkID *int64 `json:"fallback_trunk_id,omitempty" doc:"Fallback trunk when the first one is down or full"`
	Position        int    `json:"position" required:"false"`
	Enabled         bool   `json:"enabled" default:"true" required:"false"`
}

// InboundRouteFields describes an inbound route.
type InboundRouteFields struct {
	Name               string `json:"name" minLength:"1" maxLength:"100" example:"Reception"`
	TrunkID            *int64 `json:"trunk_id,omitempty" doc:"Only for this trunk; empty = all"`
	Number             string `json:"number" minLength:"1" maxLength:"32" example:"0" doc:"Full number, extension suffix of the base number, or * for everything else"`
	TargetType         string `json:"target_type" enum:"extension,group,chain,queue,ivr,voicemail" default:"extension" required:"false"`
	Target             string `json:"target" minLength:"1" example:"101" doc:"Extension number or ID of the group or chain"`
	OffhoursTargetType string `json:"offhours_target_type,omitempty" enum:"extension,group,chain,queue,ivr,voicemail," required:"false"`
	OffhoursTarget     string `json:"offhours_target,omitempty" required:"false" doc:"Target outside the schedule's hours"`
	ScheduleID         *int64 `json:"schedule_id,omitempty"`
	Enabled            bool   `json:"enabled" default:"true" required:"false"`
}

type OutboundListOut struct{ Body []store.OutboundRoute }
type OutboundOut struct{ Body store.OutboundRoute }
type OutboundCreateIn struct{ Body OutboundRouteFields }
type OutboundUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body OutboundRouteFields
}
type InboundListOut struct{ Body []store.InboundRoute }
type InboundOut struct{ Body store.InboundRoute }
type InboundCreateIn struct{ Body InboundRouteFields }
type InboundUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body InboundRouteFields
}

func outboundFrom(id int64, f OutboundRouteFields) store.OutboundRoute {
	return store.OutboundRoute{ID: id, Name: strings.TrimSpace(f.Name), Prefix: f.Prefix, StripPrefix: f.StripPrefix, TrunkID: f.TrunkID,
		FallbackTrunkID: f.FallbackTrunkID, Position: f.Position, Enabled: f.Enabled}
}

func (a *API) inboundFrom(ctx context.Context, id int64, f InboundRouteFields) (store.InboundRoute, error) {
	r := store.InboundRoute{ID: id, Name: strings.TrimSpace(f.Name), TrunkID: f.TrunkID, Number: strings.TrimSpace(f.Number), TargetType: f.TargetType,
		Target: strings.TrimSpace(f.Target), OffhoursTargetType: f.OffhoursTargetType, OffhoursTarget: strings.TrimSpace(f.OffhoursTarget), ScheduleID: f.ScheduleID, Enabled: f.Enabled}
	if r.Number != "*" {
		r.Number = dialplan.Clean(r.Number)
	}
	if r.TargetType == "" {
		r.TargetType = "extension"
	}
	if r.OffhoursTarget == "" {
		r.OffhoursTargetType = ""
	} else if r.OffhoursTargetType == "" {
		r.OffhoursTargetType = "extension"
	}
	check := func(kind, target string) error {
		if kind == "external" {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
		}
		return a.checkTarget(ctx, kind, target)
	}
	if err := check(r.TargetType, r.Target); err != nil {
		return r, err
	}
	if r.OffhoursTarget != "" {
		if err := check(r.OffhoursTargetType, r.OffhoursTarget); err != nil {
			return r, err
		}
	}
	if r.Number == "" {
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.number_required")
	}
	return r, nil
}

// routeErr translates errors when saving routes.
func (a *API) routeErr(ctx context.Context, err error, notFound string) error {
	if errors.Is(err, store.ErrReference) {
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
	}
	return a.storeErr(ctx, err, notFound)
}

// --- schedules ---

// Schedule is a schedule with opening hours and holidays.
type Schedule struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name" example:"Office hours"`
	Windows  []dialplan.Window `json:"windows" doc:"Time windows when open"`
	Holidays []string          `json:"holidays" example:"[\"12-24\",\"2026-04-03\",\"2026-07-20..2026-08-07\"]" doc:"Closed days: YYYY-MM-DD once, MM-DD every year, or a range FROM..TO"`
	Timezone string            `json:"timezone" example:"Europe/Berlin"`
	Region   string            `json:"holiday_region" example:"DE-BY" doc:"Public holidays of this region are closed days (empty = none)"`
	OpenNow  bool              `json:"open_now"`
}

// ScheduleFields describes a schedule.
type ScheduleFields struct {
	Name     string            `json:"name" minLength:"1" maxLength:"100"`
	Windows  []dialplan.Window `json:"windows"`
	Holidays []string          `json:"holidays,omitempty" required:"false"`
	Timezone string            `json:"timezone,omitempty" default:"Europe/Berlin" required:"false"`
	Region   string            `json:"holiday_region,omitempty" required:"false" example:"DE-BY"`
}

type ScheduleListOut struct{ Body []Schedule }
type ScheduleOut struct{ Body Schedule }
type ScheduleCreateIn struct{ Body ScheduleFields }
type ScheduleUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body ScheduleFields
}

func scheduleOut(sc store.Schedule) Schedule {
	out := Schedule{ID: sc.ID, Name: sc.Name, Timezone: sc.Timezone, Region: sc.HolidayRegion, Windows: []dialplan.Window{}, Holidays: []string{}, OpenNow: dialplan.Open(sc, time.Now())}
	_ = json.Unmarshal([]byte(sc.Rules), &out.Windows)
	_ = json.Unmarshal([]byte(sc.Holidays), &out.Holidays)
	return out
}

func (a *API) scheduleFrom(ctx context.Context, id int64, f ScheduleFields) (store.Schedule, error) {
	sc := store.Schedule{ID: id, Name: strings.TrimSpace(f.Name), Timezone: f.Timezone, HolidayRegion: f.Region}
	if !holidays.Valid(sc.HolidayRegion) {
		return sc, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_region")
	}
	if sc.Timezone == "" {
		sc.Timezone = "Europe/Berlin"
	}
	if _, err := time.LoadLocation(sc.Timezone); err != nil {
		return sc, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_timezone")
	}
	if f.Windows == nil {
		f.Windows = []dialplan.Window{}
	}
	rules, _ := json.Marshal(f.Windows)
	if _, _, err := dialplan.ParseRules(string(rules)); err != nil {
		return sc, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_schedule")
	}
	for _, w := range f.Windows {
		for _, d := range w.Days {
			if d < 0 || d > 6 {
				return sc, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_schedule")
			}
		}
	}
	hol := []string{}
	for _, h := range f.Holidays {
		h = strings.ReplaceAll(strings.TrimSpace(h), " ", "")
		if h == "" {
			continue
		}
		if !dialplan.ValidDay(h) {
			return sc, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_schedule")
		}
		hol = append(hol, h)
	}
	hb, _ := json.Marshal(hol)
	sc.Rules, sc.Holidays = string(rules), string(hb)
	return sc, nil
}

// --- permissions ---

type PermissionsOut struct{ Body store.Permissions }
type PermissionsIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body store.Permissions
}

func (a *API) reloadTrunks(ctx context.Context) {
	if err := a.SIP.ReloadTrunks(ctx); err != nil {
		a.Log.Error("reload trunks", "err", err)
	}
}

func (a *API) registerRouting() {
	const tagT, tagR = "Trunks", "Routing"

	huma.Register(a.huma, op(http.MethodGet, "/trunks", "list-trunks", "All trunks with status", tagT, "read"),
		func(ctx context.Context, _ *struct{}) (*TrunkListOut, error) {
			list, err := a.Store.ListTrunks(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			st := a.SIP.TrunkStatuses()
			out := &TrunkListOut{Body: []Trunk{}}
			for _, t := range list {
				out.Body = append(out.Body, a.trunkOut(t, st))
			}
			return out, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/trunks/{id}", "get-trunk", "Get a trunk", tagT, "read"),
		func(ctx context.Context, in *IDPath) (*TrunkOut, error) {
			t, err := a.Store.GetTrunk(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.trunk_not_found")
			}
			return &TrunkOut{Body: a.trunkOut(t, a.SIP.TrunkStatuses())}, nil
		})
	create := op(http.MethodPost, "/trunks", "create-trunk", "Create trunk", tagT, "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create, func(ctx context.Context, in *TrunkCreateIn) (*TrunkOut, error) {
		t := store.Trunk{Port: 5060, Transport: "udp", Register: true, RegisterExpiry: 600, CountryCode: "49", NumberFormat: "e164", CIDPrefix: "0", Enabled: true}
		if err := a.applyTrunk(ctx, &t, in.Body); err != nil {
			return nil, err
		}
		if err := a.Store.SaveTrunk(ctx, &t); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "trunk", strconv.FormatInt(t.ID, 10), t.Name)
		a.reloadTrunks(ctx)
		t, _ = a.Store.GetTrunk(ctx, t.ID)
		return &TrunkOut{Body: a.trunkOut(t, a.SIP.TrunkStatuses())}, nil
	})
	huma.Register(a.huma, op(http.MethodPatch, "/trunks/{id}", "update-trunk", "Update trunk (only fields set)", tagT, "admin"),
		func(ctx context.Context, in *TrunkUpdateIn) (*TrunkOut, error) {
			t, err := a.Store.GetTrunk(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.trunk_not_found")
			}
			if err := a.applyTrunk(ctx, &t, in.Body); err != nil {
				return nil, err
			}
			if err := a.Store.SaveTrunk(ctx, &t); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.trunk_not_found")
			}
			a.audit(ctx, "update", "trunk", strconv.FormatInt(t.ID, 10), t.Name)
			a.reloadTrunks(ctx)
			t, _ = a.Store.GetTrunk(ctx, t.ID)
			return &TrunkOut{Body: a.trunkOut(t, a.SIP.TrunkStatuses())}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/trunks/{id}", "delete-trunk", "Delete trunk (its routes are deleted too)", tagT, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteTrunk(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.trunk_not_found")
			}
			a.audit(ctx, "delete", "trunk", strconv.FormatInt(in.ID, 10), "")
			a.reloadTrunks(ctx)
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/trunks/{id}/test", "test-trunk", "Test the connection to the provider", tagT, "admin"),
		func(ctx context.Context, in *IDPath) (*struct{ Body sipcore.TrunkStatus }, error) {
			st, err := a.SIP.TestTrunk(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.trunk_not_found")
			}
			return &struct{ Body sipcore.TrunkStatus }{Body: st}, nil
		})

	// outbound routes
	huma.Register(a.huma, op(http.MethodGet, "/routes/outbound", "list-outbound-routes", "Outbound routes", tagR, "read"),
		func(ctx context.Context, _ *struct{}) (*OutboundListOut, error) {
			list, err := a.Store.ListOutboundRoutes(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &OutboundListOut{Body: list}, nil
		})
	oc := op(http.MethodPost, "/routes/outbound", "create-outbound-route", "Create outbound route", tagR, "admin")
	oc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, oc, func(ctx context.Context, in *OutboundCreateIn) (*OutboundOut, error) {
		r := outboundFrom(0, in.Body)
		if err := a.Store.SaveOutboundRoute(ctx, &r); err != nil {
			return nil, a.routeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "outbound_route", strconv.FormatInt(r.ID, 10), r.Prefix)
		return &OutboundOut{Body: r}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/routes/outbound/{id}", "update-outbound-route", "Update outbound route", tagR, "admin"),
		func(ctx context.Context, in *OutboundUpdateIn) (*OutboundOut, error) {
			r := outboundFrom(in.ID, in.Body)
			if err := a.Store.SaveOutboundRoute(ctx, &r); err != nil {
				return nil, a.routeErr(ctx, err, "api.error.route_not_found")
			}
			a.audit(ctx, "update", "outbound_route", strconv.FormatInt(r.ID, 10), r.Prefix)
			return &OutboundOut{Body: r}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/routes/outbound/{id}", "delete-outbound-route", "Delete outbound route", tagR, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteOutboundRoute(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.route_not_found")
			}
			a.audit(ctx, "delete", "outbound_route", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})

	// inbound routes
	huma.Register(a.huma, op(http.MethodGet, "/routes/inbound", "list-inbound-routes", "Inbound routes", tagR, "read"),
		func(ctx context.Context, _ *struct{}) (*InboundListOut, error) {
			list, err := a.Store.ListInboundRoutes(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &InboundListOut{Body: list}, nil
		})
	ic := op(http.MethodPost, "/routes/inbound", "create-inbound-route", "Create inbound route", tagR, "admin")
	ic.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, ic, func(ctx context.Context, in *InboundCreateIn) (*InboundOut, error) {
		r, err := a.inboundFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveInboundRoute(ctx, &r); err != nil {
			return nil, a.routeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "inbound_route", strconv.FormatInt(r.ID, 10), r.Number+" > "+r.Target)
		return &InboundOut{Body: r}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/routes/inbound/{id}", "update-inbound-route", "Update inbound route", tagR, "admin"),
		func(ctx context.Context, in *InboundUpdateIn) (*InboundOut, error) {
			r, err := a.inboundFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveInboundRoute(ctx, &r); err != nil {
				return nil, a.routeErr(ctx, err, "api.error.route_not_found")
			}
			a.audit(ctx, "update", "inbound_route", strconv.FormatInt(r.ID, 10), r.Number+" > "+r.Target)
			return &InboundOut{Body: r}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/routes/inbound/{id}", "delete-inbound-route", "Delete inbound route", tagR, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteInboundRoute(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.route_not_found")
			}
			a.audit(ctx, "delete", "inbound_route", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})

	// schedules
	huma.Register(a.huma, op(http.MethodGet, "/schedules", "list-schedules", "Schedules", tagR, "read"),
		func(ctx context.Context, _ *struct{}) (*ScheduleListOut, error) {
			list, err := a.Store.ListSchedules(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := &ScheduleListOut{Body: []Schedule{}}
			for _, sc := range list {
				out.Body = append(out.Body, scheduleOut(sc))
			}
			return out, nil
		})
	sc := op(http.MethodPost, "/schedules", "create-schedule", "Create schedule", tagR, "admin")
	sc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, sc, func(ctx context.Context, in *ScheduleCreateIn) (*ScheduleOut, error) {
		s, err := a.scheduleFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveSchedule(ctx, &s); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "schedule", strconv.FormatInt(s.ID, 10), s.Name)
		return &ScheduleOut{Body: scheduleOut(s)}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/schedules/{id}", "update-schedule", "Update schedule", tagR, "admin"),
		func(ctx context.Context, in *ScheduleUpdateIn) (*ScheduleOut, error) {
			s, err := a.scheduleFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveSchedule(ctx, &s); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.schedule_not_found")
			}
			a.audit(ctx, "update", "schedule", strconv.FormatInt(s.ID, 10), s.Name)
			return &ScheduleOut{Body: scheduleOut(s)}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/schedules/{id}", "delete-schedule", "Delete schedule", tagR, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteSchedule(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.schedule_not_found")
			}
			a.audit(ctx, "delete", "schedule", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})

	// permissions
	huma.Register(a.huma, op(http.MethodGet, "/extensions/{id}/permissions", "get-permissions", "Dialing permissions of an extension", "Extensions", "read"),
		func(ctx context.Context, in *IDPath) (*PermissionsOut, error) {
			if _, err := a.Store.GetExtension(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			p, err := a.Store.GetPermissions(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &PermissionsOut{Body: p}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/extensions/{id}/permissions", "set-permissions", "Set dialing permissions", "Extensions", "admin"),
		func(ctx context.Context, in *PermissionsIn) (*PermissionsOut, error) {
			if _, err := a.Store.GetExtension(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			if in.Body.AllowedTrunks == nil {
				in.Body.AllowedTrunks = []int64{}
			}
			if err := a.Store.SetPermissions(ctx, in.ID, in.Body); err != nil {
				return nil, a.routeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "permissions", strconv.FormatInt(in.ID, 10), "")
			return &PermissionsOut{Body: in.Body}, nil
		})
}
