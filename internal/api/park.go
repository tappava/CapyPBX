package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

type ParkedOut struct{ Body []sipcore.ParkedCall }
type ParkSettingsOut struct{ Body store.ParkSettings }
type ParkSettingsIn struct{ Body store.ParkSettings }

func (a *API) registerPark() {
	const tag = "Call parking"
	huma.Register(a.huma, op(http.MethodGet, "/park", "list-parked-calls", "Parked calls", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*ParkedOut, error) {
			out := &ParkedOut{Body: []sipcore.ParkedCall{}}
			if a.SIP != nil {
				out.Body = a.SIP.ParkedCalls()
			}
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/park/settings", "get-park-settings", "Call parking settings", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*ParkSettingsOut, error) {
			p, err := a.Store.GetParkSettings(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &ParkSettingsOut{Body: p}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/park/settings", "set-park-settings", "Change call parking settings", tag, "admin"),
		func(ctx context.Context, in *ParkSettingsIn) (*ParkSettingsOut, error) {
			p := in.Body
			p.Number = strings.TrimSpace(p.Number)
			p.Fallback = strings.TrimSpace(p.Fallback)
			if !internalNumberRE.MatchString(p.Number) || p.FirstSlot < 10 || p.Slots < 1 || p.Slots > 50 {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.park_invalid")
			}
			if p.TimeoutSeconds == 0 {
				p.TimeoutSeconds = store.DefaultParkSettings.TimeoutSeconds
			}
			if p.Enabled {
				if slotsContain(p, p.Number) {
					return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.park_invalid")
				}
				for _, n := range append([]string{p.Number}, p.SlotNumbers()...) {
					if owner, err := a.Store.NumberOwner(ctx, n); err == nil && owner != "" && owner != "park:0" {
						return nil, a.errorf(ctx, http.StatusConflict, "api.error.park_number_taken", "number", n)
					}
				}
			}
			if p.Fallback == "" {
				p.FallbackType = ""
			} else if err := a.checkTarget(ctx, p.FallbackType, p.Fallback); err != nil {
				return nil, err
			}
			if err := a.Store.SetParkSettings(ctx, p); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "park", p.Number, strconv.Itoa(p.FirstSlot)+"+"+strconv.Itoa(p.Slots))
			a.Bus.Publish(events.ParkChanged, map[string]any{"settings": p})
			return &ParkSettingsOut{Body: p}, nil
		})
}

func slotsContain(p store.ParkSettings, n string) bool {
	for _, s := range p.SlotNumbers() {
		if s == n {
			return true
		}
	}
	return false
}
