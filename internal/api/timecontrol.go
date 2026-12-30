package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/dialplan"
	"capypbx/internal/holidays"
	"capypbx/internal/store"
)

// HolidayRegion is a selectable region for public holidays.
type HolidayRegion struct {
	Code string `json:"code" example:"DE-BY"`
	Name string `json:"name" example:"Bavaria"`
}

// HolidayDay is one public holiday.
type HolidayDay struct {
	Date string `json:"date" example:"2026-12-25"`
	Name string `json:"name" example:"Christmas Day"`
}

type HolidayRegionsOut struct{ Body []HolidayRegion }
type HolidaysIn struct {
	Region string `query:"region" required:"true" example:"DE-BY"`
	Year   int    `query:"year" minimum:"1970" maximum:"2200" required:"false"`
}
type HolidaysOut struct{ Body []HolidayDay }

// TimeRule redirects calls of an inbound route, group or chain while a
// schedule is closed (or open).
type TimeRule struct {
	ID         int64  `json:"id"`
	OwnerType  string `json:"owner_type" enum:"route,group,chain"`
	OwnerID    int64  `json:"owner_id"`
	Position   int    `json:"position"`
	ScheduleID int64  `json:"schedule_id"`
	ActiveWhen string `json:"active_when" enum:"closed,open"`
	TargetType string `json:"target_type" enum:"extension,group,chain,queue,ivr,voicemail,external"`
	Target     string `json:"target"`
	Note       string `json:"note"`
	Enabled    bool   `json:"enabled"`
	ActiveNow  bool   `json:"active_now" doc:"true when the rule would redirect a call right now"`
}

// TimeRuleFields are the writable fields of a time rule.
type TimeRuleFields struct {
	OwnerType  string `json:"owner_type" enum:"route,group,chain" doc:"what the rule belongs to"`
	OwnerID    int64  `json:"owner_id" minimum:"1"`
	Position   int    `json:"position,omitempty" required:"false" doc:"evaluation order, lowest first; the first matching rule wins"`
	ScheduleID int64  `json:"schedule_id" minimum:"1"`
	ActiveWhen string `json:"active_when,omitempty" enum:"closed,open" default:"closed" required:"false" doc:"closed: redirect outside the schedule's hours, on holidays and listed days; open: redirect during the hours"`
	TargetType string `json:"target_type" enum:"extension,group,chain,queue,ivr,voicemail,external"`
	Target     string `json:"target"`
	Note       string `json:"note,omitempty" required:"false" maxLength:"200"`
	Enabled    *bool  `json:"enabled,omitempty" required:"false" default:"true"`
}

type TimeRuleListOut struct{ Body []TimeRule }
type TimeRuleOut struct{ Body TimeRule }
type TimeRuleCreateIn struct{ Body TimeRuleFields }
type TimeRuleUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body TimeRuleFields
}

func (a *API) timeRuleOut(ctx context.Context, r store.TimeRule, scheds map[int64]store.Schedule) TimeRule {
	out := TimeRule{ID: r.ID, OwnerType: r.OwnerType, OwnerID: r.OwnerID, Position: r.Position, ScheduleID: r.ScheduleID,
		ActiveWhen: r.ActiveWhen, TargetType: r.TargetType, Target: r.Target, Note: r.Note, Enabled: r.Enabled}
	if sc, ok := scheds[r.ScheduleID]; ok && r.Enabled {
		out.ActiveNow = dialplan.Open(sc, time.Now()) == (r.ActiveWhen == "open")
	}
	return out
}

func (a *API) scheduleMap(ctx context.Context) (map[int64]store.Schedule, error) {
	list, err := a.Store.ListSchedules(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[int64]store.Schedule, len(list))
	for _, sc := range list {
		m[sc.ID] = sc
	}
	return m, nil
}

func (a *API) timeRuleFrom(ctx context.Context, id int64, f TimeRuleFields) (store.TimeRule, error) {
	r := store.TimeRule{ID: id, OwnerType: f.OwnerType, OwnerID: f.OwnerID, Position: f.Position, ScheduleID: f.ScheduleID,
		ActiveWhen: f.ActiveWhen, TargetType: f.TargetType, Target: strings.TrimSpace(f.Target), Note: strings.TrimSpace(f.Note), Enabled: f.Enabled == nil || *f.Enabled}
	if r.ActiveWhen == "" {
		r.ActiveWhen = "closed"
	}
	if r.ActiveWhen != "closed" && r.ActiveWhen != "open" {
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
	}
	var err error
	switch r.OwnerType {
	case store.RuleOwnerGroup:
		_, err = a.Store.GetGroup(ctx, r.OwnerID)
	case store.RuleOwnerChain:
		_, err = a.Store.GetChain(ctx, r.OwnerID)
	case store.RuleOwnerRoute:
		var routes []store.InboundRoute
		routes, err = a.Store.ListInboundRoutes(ctx)
		if err == nil {
			err = store.ErrNotFound
			for _, rt := range routes {
				if rt.ID == r.OwnerID {
					err = nil
					break
				}
			}
		}
	default:
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
	}
	if err != nil {
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", strconv.FormatInt(r.OwnerID, 10))
	}
	if r.OwnerType == r.TargetType && r.Target == strconv.FormatInt(r.OwnerID, 10) {
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.rule_self")
	}
	if _, err := a.Store.GetSchedule(ctx, r.ScheduleID); err != nil {
		return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.schedule_not_found")
	}
	if err := a.checkTarget(ctx, r.TargetType, r.Target); err != nil {
		return r, err
	}
	return r, nil
}

func (a *API) registerTimeControl() {
	const tag = "Time control"
	huma.Register(a.huma, op(http.MethodGet, "/holidays/regions", "list-holiday-regions", "Regions with built-in public holiday lists", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*HolidayRegionsOut, error) {
			out := &HolidayRegionsOut{Body: []HolidayRegion{}}
			for _, r := range holidays.Regions() {
				out.Body = append(out.Body, HolidayRegion{Code: r.Code, Name: a.I18n.T(lang(ctx), r.Key)})
			}
			return out, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/holidays", "list-holidays", "Public holidays of a region in a year", tag, "read"),
		func(ctx context.Context, in *HolidaysIn) (*HolidaysOut, error) {
			if in.Region == "" || !holidays.Valid(in.Region) {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_region")
			}
			year := in.Year
			if year == 0 {
				year = time.Now().Year()
			}
			out := &HolidaysOut{Body: []HolidayDay{}}
			for _, h := range holidays.For(in.Region, year) {
				out.Body = append(out.Body, HolidayDay{Date: h.Date.Format("2006-01-02"), Name: a.I18n.T(lang(ctx), h.Key)})
			}
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/time-rules", "list-time-rules", "Time rules of inbound routes, groups and chains", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*TimeRuleListOut, error) {
			list, err := a.Store.ListTimeRules(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			scheds, err := a.scheduleMap(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := &TimeRuleListOut{Body: []TimeRule{}}
			for _, r := range list {
				out.Body = append(out.Body, a.timeRuleOut(ctx, r, scheds))
			}
			return out, nil
		})
	save := func(ctx context.Context, id int64, f TimeRuleFields) (*TimeRuleOut, error) {
		r, err := a.timeRuleFrom(ctx, id, f)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveTimeRule(ctx, &r); err != nil {
			return nil, a.storeErr(ctx, err, "api.error.rule_not_found")
		}
		action := "update"
		if id == 0 {
			action = "create"
		}
		a.audit(ctx, action, "time_rule", strconv.FormatInt(r.ID, 10), r.OwnerType+" "+strconv.FormatInt(r.OwnerID, 10)+" > "+r.TargetType+" "+r.Target)
		scheds, _ := a.scheduleMap(ctx)
		return &TimeRuleOut{Body: a.timeRuleOut(ctx, r, scheds)}, nil
	}
	create := op(http.MethodPost, "/time-rules", "create-time-rule", "Create time rule", tag, "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create, func(ctx context.Context, in *TimeRuleCreateIn) (*TimeRuleOut, error) {
		return save(ctx, 0, in.Body)
	})
	huma.Register(a.huma, op(http.MethodPut, "/time-rules/{id}", "update-time-rule", "Update time rule", tag, "admin"),
		func(ctx context.Context, in *TimeRuleUpdateIn) (*TimeRuleOut, error) {
			if _, err := a.Store.GetTimeRule(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.rule_not_found")
			}
			return save(ctx, in.ID, in.Body)
		})
	huma.Register(a.huma, op(http.MethodDelete, "/time-rules/{id}", "delete-time-rule", "Delete time rule", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeleteTimeRule(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.rule_not_found")
			}
			a.audit(ctx, "delete", "time_rule", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
}
