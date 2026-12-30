package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/update"
)

type UpdateOut struct {
	Body update.Status
}

type UpdateSettingsIn struct {
	Body struct {
		Enabled bool `json:"enabled" doc:"Check for a new version once a day"`
	}
}

func (a *API) registerUpdate() {
	huma.Register(a.huma, op(http.MethodGet, "/system/update", "get-update", "Whether a newer version is available", "System", "read"),
		func(ctx context.Context, _ *struct{}) (*UpdateOut, error) {
			if a.Update == nil {
				return &UpdateOut{Body: update.Status{Current: a.Version}}, nil
			}
			return &UpdateOut{Body: a.Update.Status(ctx)}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/system/update/check", "check-update", "Check for a newer version now", "System", "admin"),
		func(ctx context.Context, _ *struct{}) (*UpdateOut, error) {
			if a.Update == nil {
				return nil, a.errorf(ctx, http.StatusNotImplemented, "api.error.not_found")
			}
			return &UpdateOut{Body: a.Update.Check(ctx)}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/settings/update", "set-update-settings", "Turn the daily update check on or off", "Settings", "admin"),
		func(ctx context.Context, in *UpdateSettingsIn) (*UpdateOut, error) {
			if a.Update == nil {
				return nil, a.errorf(ctx, http.StatusNotImplemented, "api.error.not_found")
			}
			if err := a.Update.SetEnabled(ctx, in.Body.Enabled); err != nil {
				return nil, err
			}
			a.audit(ctx, "update", "settings", "update", map[bool]string{true: "check on", false: "check off"}[in.Body.Enabled])
			return &UpdateOut{Body: a.Update.Status(ctx)}, nil
		})
}
