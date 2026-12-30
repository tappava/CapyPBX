package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// BackupTarget is a stored target; Config is sealed JSON.
type BackupTarget struct {
	ID        int64
	Name      string
	Type      string
	Config    string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

const btCols = `id, name, type, config, enabled, created_at, updated_at`

func scanBT(sc interface{ Scan(...any) error }) (BackupTarget, error) {
	var t BackupTarget
	err := sc.Scan(&t.ID, &t.Name, &t.Type, &t.Config, &t.Enabled, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

// ListBackupTargets returns all targets.
func (s *Store) ListBackupTargets(ctx context.Context) ([]BackupTarget, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+btCols+` FROM backup_targets ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BackupTarget
	for rows.Next() {
		t, err := scanBT(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetBackupTarget returns a target.
func (s *Store) GetBackupTarget(ctx context.Context, id int64) (BackupTarget, error) {
	t, err := scanBT(s.DB.QueryRowContext(ctx, `SELECT `+btCols+` FROM backup_targets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// SaveBackupTarget creates (ID 0) or updates a target.
func (s *Store) SaveBackupTarget(ctx context.Context, t *BackupTarget) error {
	now := s.now()
	if t.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO backup_targets(name, type, config, enabled, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
			t.Name, t.Type, t.Config, t.Enabled, now, now)
		if err != nil {
			return err
		}
		t.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE backup_targets SET name = ?, type = ?, config = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		t.Name, t.Type, t.Config, t.Enabled, now, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteBackupTarget removes a target (the files stay where they are).
func (s *Store) DeleteBackupTarget(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM backup_targets WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// BackupRun is one backup run.
type BackupRun struct {
	ID         int64      `json:"id"`
	Trigger    string     `json:"trigger" enum:"manual,schedule"`
	Status     string     `json:"status" enum:"running,ok,partial,failed"`
	File       string     `json:"file"`
	Size       int64      `json:"size"`
	Encrypted  bool       `json:"encrypted"`
	Details    string     `json:"details" doc:"Result per target"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// StartBackupRun records the start of a run.
func (s *Store) StartBackupRun(ctx context.Context, trigger string) (BackupRun, error) {
	now := s.now()
	r := BackupRun{Trigger: trigger, Status: "running", StartedAt: now}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO backup_runs(trigger, status, started_at, created_at, updated_at) VALUES(?, ?, ?, ?, ?)`, trigger, r.Status, now, now, now)
	if err != nil {
		return r, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

// FinishBackupRun stores the result of a run.
func (s *Store) FinishBackupRun(ctx context.Context, r *BackupRun) error {
	now := s.now()
	r.FinishedAt = &now
	_, err := s.DB.ExecContext(ctx, `UPDATE backup_runs SET status = ?, file = ?, size = ?, encrypted = ?, details = ?, error = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
		r.Status, r.File, r.Size, r.Encrypted, r.Details, r.Error, now, now, r.ID)
	return err
}

// ListBackupRuns returns the most recent runs.
func (s *Store) ListBackupRuns(ctx context.Context, limit int) ([]BackupRun, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, trigger, status, file, size, encrypted, details, error, started_at, finished_at FROM backup_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupRun{}
	for rows.Next() {
		var r BackupRun
		var fin sql.NullTime
		if err := rows.Scan(&r.ID, &r.Trigger, &r.Status, &r.File, &r.Size, &r.Encrypted, &r.Details, &r.Error, &r.StartedAt, &fin); err != nil {
			return nil, err
		}
		r.FinishedAt = timePtr(fin)
		out = append(out, r)
	}
	return out, rows.Err()
}

// FailRunningBackups marks runs that were interrupted by a stop.
func (s *Store) FailRunningBackups(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE backup_runs SET status = 'failed', error = 'interrupted', updated_at = ? WHERE status = 'running'`, s.now())
	return err
}
