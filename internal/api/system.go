package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/i18n"
	"capypbx/internal/store"
)

var startedAt = time.Now()

type SystemInfo struct {
	Name          string          `json:"name" example:"CapyPBX"`
	Version       string          `json:"version" example:"0.1.0"`
	UptimeSeconds int64           `json:"uptime_seconds"`
	Languages     []i18n.Language `json:"languages"`
	DefaultLang   string          `json:"default_language"`
}

type SystemInfoOut struct{ Body SystemInfo }

type MessagesIn struct {
	Lang string `path:"lang" example:"de" doc:"Language code"`
}

type MessagesOut struct {
	Body struct {
		Language string            `json:"language"`
		Messages map[string]string `json:"messages"`
	}
}

type HealthOut struct {
	Body struct {
		Status string `json:"status" example:"ok"`
	}
}

type AuditIn struct {
	Limit int `query:"limit" default:"100" minimum:"1" maximum:"1000"`
}

type AuditOut struct{ Body []store.AuditEntry }

type LogLevelsOut struct {
	Body map[string]string `doc:"Level per area; default applies to all others"`
}

type LogLevelsIn struct {
	Body map[string]string `doc:"e.g. {\"sip\":\"debug\"}. Values: debug, info, warn, error"`
}

func (a *API) registerSystem() {
	huma.Register(a.huma, op(http.MethodGet, "/health", "health", "Health check", "System", ""),
		func(ctx context.Context, _ *struct{}) (*HealthOut, error) {
			out := &HealthOut{}
			out.Body.Status = "ok"
			if err := a.Store.DB.PingContext(ctx); err != nil {
				out.Body.Status = "db-error"
			}
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/system/info", "get-system-info", "Name, version and languages of the PBX", "System", ""),
		func(ctx context.Context, _ *struct{}) (*SystemInfoOut, error) {
			return &SystemInfoOut{Body: SystemInfo{
				Name: "CapyPBX", Version: a.Version,
				UptimeSeconds: int64(time.Since(startedAt).Seconds()),
				Languages:     a.I18n.Languages(), DefaultLang: a.DefaultLang,
			}}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/i18n/{lang}", "get-messages", "All texts of a language", "System", ""),
		func(ctx context.Context, in *MessagesIn) (*MessagesOut, error) {
			out := &MessagesOut{}
			out.Body.Language = a.I18n.Resolve(in.Lang)
			out.Body.Messages = a.I18n.Messages(in.Lang)
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/audit", "list-audit", "Audit log: who changed what and when", "System", "admin"),
		func(ctx context.Context, in *AuditIn) (*AuditOut, error) {
			list, err := a.Store.ListAudit(ctx, in.Limit)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &AuditOut{Body: list}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/logs/levels", "get-log-levels", "Log level per area", "Logging", "admin"),
		func(ctx context.Context, _ *struct{}) (*LogLevelsOut, error) {
			return &LogLevelsOut{Body: a.Logging.Levels.Snapshot()}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/logs/levels", "set-log-levels", "Change log level per area", "Logging", "admin"),
		func(ctx context.Context, in *LogLevelsIn) (*LogLevelsOut, error) {
			a.Logging.Levels.Set(in.Body)
			a.audit(ctx, "update", "log_levels", "", "")
			return &LogLevelsOut{Body: a.Logging.Levels.Snapshot()}, nil
		})
}
