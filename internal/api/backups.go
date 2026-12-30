package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/backup"
	"capypbx/internal/store"
)

const maxRestoreUpload = 1 << 30

type backupSettingsIn struct {
	Body struct {
		backup.Settings
		Password *string `json:"password,omitempty" maxLength:"200" doc:"Encryption password; empty string = no encryption, leave out = unchanged"`
	}
}

type BackupTargetIn struct {
	Body struct {
		Name    string              `json:"name" minLength:"1" maxLength:"100" example:"NAS"`
		Enabled bool                `json:"enabled"`
		Config  backup.TargetConfig `json:"config"`
	}
}

// RestorePreview describes a backup before it is restored.
type RestorePreview struct {
	backup.Manifest
	Encrypted bool `json:"encrypted"`
}

type RestoreIn struct {
	Password string `query:"password" doc:"Password of an encrypted backup"`
	Apply    bool   `query:"apply" doc:"false = only show what is in the backup, true = restore it and restart"`
}

func (a *API) backupErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, backup.ErrNeedPassword):
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.backup_password_needed")
	case errors.Is(err, backup.ErrPassword):
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.backup_password_wrong")
	case errors.Is(err, backup.ErrNotBackup):
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.not_a_backup")
	case errors.Is(err, backup.ErrBusy):
		return a.errorf(ctx, http.StatusConflict, "api.error.backup_running")
	case errors.Is(err, store.ErrNotFound):
		return a.errorf(ctx, http.StatusNotFound, "api.error.backup_target_not_found")
	}
	return a.errorf(ctx, http.StatusBadGateway, "api.error.backup_failed", "error", err.Error())
}

// restore previews or applies a backup from r.
func (a *API) restore(ctx context.Context, r io.Reader, in RestoreIn, source string) (*struct{ Body RestorePreview }, error) {
	if !in.Apply {
		m, enc, err := backup.Preview(r, in.Password)
		if err != nil {
			return nil, a.backupErr(ctx, err)
		}
		return &struct{ Body RestorePreview }{Body: RestorePreview{Manifest: m, Encrypted: enc}}, nil
	}
	if a.Restart == nil {
		return nil, a.errorf(ctx, http.StatusNotImplemented, "api.error.restart_unavailable")
	}
	m, err := a.Backup.Stage(r, in.Password)
	if err != nil {
		return nil, a.backupErr(ctx, err)
	}
	a.audit(ctx, "restore", "backup", source, m.CreatedAt.Format("2006-01-02 15:04"))
	go a.Restart()
	return &struct{ Body RestorePreview }{Body: RestorePreview{Manifest: m}}, nil
}

func (a *API) registerBackups() {
	const tag = "Backups"
	huma.Register(a.huma, op(http.MethodGet, "/backups/settings", "get-backup-settings", "Backup schedule, retention and encryption", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body backup.Settings }, error) {
			return &struct{ Body backup.Settings }{Body: a.Backup.Settings(ctx)}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/backups/settings", "set-backup-settings", "Change the backup schedule, retention and encryption", tag, "admin"),
		func(ctx context.Context, in *backupSettingsIn) (*struct{ Body backup.Settings }, error) {
			if in.Body.Password != nil && *in.Body.Password != "" && len(*in.Body.Password) < 8 {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.backup_password_short")
			}
			if err := a.Backup.SetSettings(ctx, in.Body.Settings, in.Body.Password); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			details := ""
			if in.Body.Password != nil {
				details = "password"
			}
			a.audit(ctx, "update", "backup_settings", "", details)
			return &struct{ Body backup.Settings }{Body: a.Backup.Settings(ctx)}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/backups/targets", "list-backup-targets", "Backup targets (without any, the built-in folder data/backups is used)", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []backup.TargetInfo }, error) {
			l, err := a.Backup.Targets(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &struct{ Body []backup.TargetInfo }{Body: l}, nil
		})
	checkTarget := func(ctx context.Context, c backup.TargetConfig) error {
		ok := false
		switch c.Type {
		case backup.TypeLocal:
			ok = strings.TrimSpace(c.Path) != ""
		case backup.TypeSFTP:
			ok = c.Host != "" && c.User != "" && (c.Password != "" || c.PrivateKey != "")
		case backup.TypeS3:
			ok = c.Endpoint != "" && c.Bucket != "" && c.AccessKey != "" && c.SecretKey != ""
		}
		if !ok {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.backup_target_incomplete")
		}
		return nil
	}
	huma.Register(a.huma, op(http.MethodPost, "/backups/targets", "create-backup-target", "Add a backup target", tag, "admin"),
		func(ctx context.Context, in *BackupTargetIn) (*struct{ Body backup.TargetInfo }, error) {
			if err := checkTarget(ctx, in.Body.Config); err != nil {
				return nil, err
			}
			id, err := a.Backup.SaveTarget(ctx, 0, in.Body.Name, in.Body.Enabled, in.Body.Config)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "backup_target", in.Body.Name, in.Body.Config.Type)
			return &struct{ Body backup.TargetInfo }{Body: backup.TargetInfo{ID: id, Name: in.Body.Name, Enabled: in.Body.Enabled}}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/backups/targets/{id}", "update-backup-target", "Change a backup target (secrets sent as ******** stay unchanged)", tag, "admin"),
		func(ctx context.Context, in *struct {
			ID int64 `path:"id" minimum:"1"`
			BackupTargetIn
		}) (*struct{ Body backup.TargetInfo }, error) {
			if err := checkTarget(ctx, in.Body.Config); err != nil {
				return nil, err
			}
			if _, err := a.Backup.SaveTarget(ctx, in.ID, in.Body.Name, in.Body.Enabled, in.Body.Config); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.backup_target_not_found")
			}
			a.audit(ctx, "update", "backup_target", in.Body.Name, in.Body.Config.Type)
			return &struct{ Body backup.TargetInfo }{Body: backup.TargetInfo{ID: in.ID, Name: in.Body.Name, Enabled: in.Body.Enabled}}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/backups/targets/{id}", "delete-backup-target", "Remove a backup target (its files stay)", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			if err := a.Store.DeleteBackupTarget(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.backup_target_not_found")
			}
			a.audit(ctx, "delete", "backup_target", strconv.FormatInt(in.ID, 10), "")
			return nil, nil
		})

	type BackupTargetPath struct {
		ID int64 `path:"id" minimum:"0" doc:"0 = the built-in folder"`
	}
	huma.Register(a.huma, op(http.MethodPost, "/backups/targets/{id}/test", "test-backup-target", "Check that a target can be reached", tag, "admin"),
		func(ctx context.Context, in *BackupTargetPath) (*struct {
			Body struct {
				Files int `json:"files" doc:"Backups found at the target"`
			}
		}, error) {
			n, err := a.Backup.Test(ctx, in.ID)
			if err != nil {
				return nil, a.backupErr(ctx, err)
			}
			out := &struct {
				Body struct {
					Files int `json:"files" doc:"Backups found at the target"`
				}
			}{}
			out.Body.Files = n
			return out, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/backups/targets/{id}/files", "list-backup-files", "Backups at a target, newest first", tag, "admin"),
		func(ctx context.Context, in *BackupTargetPath) (*struct{ Body []backup.Object }, error) {
			l, err := a.Backup.Files(ctx, in.ID)
			if err != nil {
				return nil, a.backupErr(ctx, err)
			}
			if l == nil {
				l = []backup.Object{}
			}
			return &struct{ Body []backup.Object }{Body: l}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/backups/targets/{id}/files/{name}", "download-backup", "Download a backup file", tag, "admin"),
		func(ctx context.Context, in *struct {
			BackupTargetPath
			Name string `path:"name"`
		}) (*huma.StreamResponse, error) {
			rc, err := a.Backup.Fetch(ctx, in.ID, in.Name)
			if err != nil {
				return nil, a.backupErr(ctx, err)
			}
			return &huma.StreamResponse{Body: func(hc huma.Context) {
				defer rc.Close()
				hc.SetHeader("Content-Type", "application/octet-stream")
				hc.SetHeader("Content-Disposition", `attachment; filename="`+in.Name+`"`)
				_, _ = io.Copy(hc.BodyWriter(), rc)
			}}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/backups/targets/{id}/files/{name}/restore", "restore-backup-from-target", "Preview or restore a backup stored at a target", tag, "admin"),
		func(ctx context.Context, in *struct {
			BackupTargetPath
			Name string `path:"name"`
			RestoreIn
		}) (*struct{ Body RestorePreview }, error) {
			rc, err := a.Backup.Fetch(ctx, in.ID, in.Name)
			if err != nil {
				return nil, a.backupErr(ctx, err)
			}
			defer rc.Close()
			return a.restore(ctx, rc, in.RestoreIn, in.Name)
		})

	up := op(http.MethodPost, "/backups/restore", "restore-backup-upload", "Preview or restore an uploaded backup file", tag, "admin")
	up.MaxBodyBytes = maxRestoreUpload
	huma.Register(a.huma, up,
		func(ctx context.Context, in *struct {
			RestoreIn
			RawBody []byte `contentType:"application/octet-stream"`
		}) (*struct{ Body RestorePreview }, error) {
			return a.restore(ctx, bytes.NewReader(in.RawBody), in.RestoreIn, "upload")
		})

	huma.Register(a.huma, op(http.MethodPost, "/backups/run", "run-backup", "Make a backup now", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body store.BackupRun }, error) {
			run, err := a.Backup.Run(context.WithoutCancel(ctx), "manual")
			if err != nil && run.ID == 0 {
				return nil, a.backupErr(ctx, err)
			}
			a.audit(ctx, "create", "backup", run.File, run.Status)
			return &struct{ Body store.BackupRun }{Body: run}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/backups/runs", "list-backup-runs", "Recent backup runs", tag, "admin"),
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" minimum:"1" maximum:"200" default:"30"`
		}) (*struct{ Body []store.BackupRun }, error) {
			l, err := a.Store.ListBackupRuns(ctx, in.Limit)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &struct{ Body []store.BackupRun }{Body: l}, nil
		})
}
