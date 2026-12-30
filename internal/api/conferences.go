package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/auth"
	"capypbx/internal/events"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

// ConferenceRoomOut is a room with its current participants.
type ConferenceRoomOut struct {
	store.ConferenceRoom
	HasPIN     bool                       `json:"has_pin" doc:"Participants need a PIN"`
	HasHostPIN bool                       `json:"has_host_pin" doc:"Hosts have a PIN"`
	Members    []sipcore.ConferenceMember `json:"members"`
}

type ConferenceFields struct {
	Number        string `json:"number" example:"850" doc:"2 to 6 digits, not starting with 0"`
	Name          string `json:"name" minLength:"1" maxLength:"100" example:"Team meeting"`
	PIN           string `json:"pin,omitempty" required:"false" maxLength:"12" doc:"PIN for participants (digits), empty = none"`
	HostPIN       string `json:"host_pin,omitempty" required:"false" maxLength:"12" doc:"PIN for hosts (digits), empty = no hosts"`
	MaxMembers    int    `json:"max_members,omitempty" required:"false" minimum:"2" maximum:"50" default:"10"`
	WaitForHost   bool   `json:"wait_for_host,omitempty" required:"false" doc:"Participants hear music until a host joins (needs a host PIN)"`
	EndWithHost   bool   `json:"end_with_host,omitempty" required:"false" doc:"The conference ends for everyone when the last host leaves"`
	AnnounceCount *bool  `json:"announce_count,omitempty" required:"false" doc:"Say how many participants are in the room when someone joins (default on)"`
}

type ConferenceIn struct{ Body ConferenceFields }
type ConferenceUpdateIn struct {
	ID   int64 `path:"id"`
	Body ConferenceFields
}
type ConferenceOut struct{ Body ConferenceRoomOut }
type ConferenceListOut struct{ Body []ConferenceRoomOut }

type MemberPath struct {
	ID       int64 `path:"id"`
	MemberID int64 `path:"member"`
}

var confPINRE = regexp.MustCompile(`^[0-9]{0,12}$`)

func (a *API) registerConferences() {
	const tag = "Conference rooms"
	out := func(ctx context.Context, r store.ConferenceRoom) ConferenceRoomOut {
		o := ConferenceRoomOut{ConferenceRoom: r, HasPIN: r.PIN != "", HasHostPIN: r.HostPIN != "", Members: []sipcore.ConferenceMember{}}
		if !auth.FromContext(ctx).Has(auth.ScopeAdmin) {
			o.PIN, o.HostPIN = "", "" // the PINs are for those who manage the rooms
		}
		if a.SIP != nil {
			o.Members = a.SIP.ConferenceMembers(r.ID)
		}
		return o
	}
	from := func(ctx context.Context, id int64, f ConferenceFields) (store.ConferenceRoom, error) {
		r := store.ConferenceRoom{ID: id, Number: strings.TrimSpace(f.Number), Name: strings.TrimSpace(f.Name), PIN: strings.TrimSpace(f.PIN),
			HostPIN: strings.TrimSpace(f.HostPIN), MaxMembers: f.MaxMembers, WaitForHost: f.WaitForHost, EndWithHost: f.EndWithHost, AnnounceCount: true}
		if f.AnnounceCount != nil {
			r.AnnounceCount = *f.AnnounceCount
		}
		if r.MaxMembers == 0 {
			r.MaxMembers = 10
		}
		if r.Number == "" {
			return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_number")
		}
		if !confPINRE.MatchString(r.PIN) || !confPINRE.MatchString(r.HostPIN) || (r.HostPIN != "" && r.HostPIN == r.PIN) {
			return r, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.conference_pin_invalid")
		}
		if r.HostPIN == "" {
			r.WaitForHost, r.EndWithHost = false, false
		}
		self := ""
		if id != 0 {
			self = "conference:" + strconv.FormatInt(id, 10)
		}
		return r, a.checkNumber(ctx, r.Number, self)
	}
	changed := func(ctx context.Context, action string, r store.ConferenceRoom) {
		a.audit(ctx, action, "conference", strconv.FormatInt(r.ID, 10), r.Number+" "+r.Name)
		a.Bus.Publish(events.ConferenceChanged, map[string]any{"room_id": r.ID, "number": r.Number})
	}

	huma.Register(a.huma, op(http.MethodGet, "/conferences", "list-conferences", "Conference rooms with their participants", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*ConferenceListOut, error) {
			list, err := a.Store.ListConferenceRooms(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			res := &ConferenceListOut{Body: make([]ConferenceRoomOut, 0, len(list))}
			for _, r := range list {
				res.Body = append(res.Body, out(ctx, r))
			}
			return res, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/conferences/{id}", "get-conference", "Conference room", tag, "read"),
		func(ctx context.Context, in *IDPath) (*ConferenceOut, error) {
			r, err := a.Store.GetConferenceRoom(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.conference_not_found")
			}
			return &ConferenceOut{Body: out(ctx, r)}, nil
		})
	create := op(http.MethodPost, "/conferences", "create-conference", "Create a conference room", tag, "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create,
		func(ctx context.Context, in *ConferenceIn) (*ConferenceOut, error) {
			r, err := from(ctx, 0, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveConferenceRoom(ctx, &r); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			changed(ctx, "create", r)
			return &ConferenceOut{Body: out(ctx, r)}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/conferences/{id}", "update-conference", "Change a conference room", tag, "admin"),
		func(ctx context.Context, in *ConferenceUpdateIn) (*ConferenceOut, error) {
			if _, err := a.Store.GetConferenceRoom(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.conference_not_found")
			}
			r, err := from(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveConferenceRoom(ctx, &r); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.conference_not_found")
			}
			r, _ = a.Store.GetConferenceRoom(ctx, in.ID)
			changed(ctx, "update", r)
			return &ConferenceOut{Body: out(ctx, r)}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/conferences/{id}", "delete-conference", "Delete a conference room", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			r, err := a.Store.GetConferenceRoom(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.conference_not_found")
			}
			if err := a.Store.DeleteConferenceRoom(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.conference_not_found")
			}
			if a.SIP != nil {
				for _, m := range a.SIP.ConferenceMembers(in.ID) {
					a.SIP.KickConferenceMember(in.ID, m.ID)
				}
			}
			changed(ctx, "delete", r)
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/conferences/{id}/members/{member}", "mute-conference-member", "Mute or unmute a participant", tag, "calls"),
		func(ctx context.Context, in *struct {
			MemberPath
			Body struct {
				Muted bool `json:"muted"`
			}
		}) (*Empty, error) {
			if a.SIP == nil || !a.SIP.MuteConferenceMember(in.ID, in.MemberID, in.Body.Muted) {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.member_not_found")
			}
			a.audit(ctx, map[bool]string{true: "mute", false: "unmute"}[in.Body.Muted], "conference", strconv.FormatInt(in.ID, 10), "member "+strconv.FormatInt(in.MemberID, 10))
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/conferences/{id}/members/{member}", "kick-conference-member", "Remove a participant (their call ends)", tag, "calls"),
		func(ctx context.Context, in *MemberPath) (*Empty, error) {
			if a.SIP == nil || !a.SIP.KickConferenceMember(in.ID, in.MemberID) {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.member_not_found")
			}
			a.audit(ctx, "kick", "conference", strconv.FormatInt(in.ID, 10), "member "+strconv.FormatInt(in.MemberID, 10))
			return &Empty{}, nil
		})
}
