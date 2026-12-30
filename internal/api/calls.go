package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

type CallListOut struct{ Body []sipcore.CallInfo }

type CallIDPath struct {
	ID string `path:"id" minLength:"1"`
}

type CallRecordsIn struct {
	Number    string `query:"number" doc:"Only calls from or to this number"`
	Search    string `query:"search" maxLength:"100" doc:"Only calls where a number or name contains this text"`
	Direction string `query:"direction" enum:"internal,inbound,outbound" doc:"Only calls in this direction"`
	Answered  bool   `query:"answered" doc:"Only answered calls"`
	Missed    bool   `query:"missed" doc:"Only missed calls: calls from outside that nobody answered, without blocked callers"`
	Recorded  bool   `query:"recorded" doc:"Only calls with a recording"`
	Days      int    `query:"days" minimum:"0" maximum:"3650" doc:"Only calls of the last days, 1 = since midnight (server time), 0 = no limit"`
	Limit     int    `query:"limit" default:"100" minimum:"1" maximum:"1000"`
}

type CallRecordsOut struct{ Body []store.CallRecord }

// startOfToday is the last midnight in the time zone of the server.
func startOfToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

// searchText cleans up what was typed into the search. Numbers are stored
// without separators, so "030 123-45" has to find "03012345".
func searchText(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "+0123456789 -/().") == "" {
		return strings.NewReplacer(" ", "", "-", "", "/", "", "(", "", ")", "", ".", "").Replace(s)
	}
	return s
}

func (a *API) registerCalls() {
	huma.Register(a.huma, op(http.MethodGet, "/calls", "list-calls", "Active calls", "Calls", "read"),
		func(ctx context.Context, _ *struct{}) (*CallListOut, error) {
			return &CallListOut{Body: a.SIP.ActiveCalls()}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/calls/{id}", "hangup-call", "End call", "Calls", "calls"),
		func(ctx context.Context, in *CallIDPath) (*Empty, error) {
			if err := a.SIP.HangupCall(in.ID); errors.Is(err, sipcore.ErrNoSuchCall) {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.call_not_found")
			}
			a.audit(ctx, "hangup", "call", in.ID, "")
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/call-records", "list-call-records", "Call log", "Calls", "read"),
		func(ctx context.Context, in *CallRecordsIn) (*CallRecordsOut, error) {
			f := store.CallFilter{Number: in.Number, Search: searchText(in.Search), Direction: in.Direction,
				Answered: in.Answered, Missed: in.Missed, Recorded: in.Recorded, Limit: in.Limit}
			if in.Days > 0 {
				f.Since = startOfToday().AddDate(0, 0, 1-in.Days)
			}
			recs, err := a.Store.FindCallRecords(ctx, f)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &CallRecordsOut{Body: recs}, nil
		})
}
