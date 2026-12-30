// Package store wraps the PBX's SQLite database: opening,
// versioned migrations and the queries of the individual areas.
//
// It uses modernc.org/sqlite, a pure Go SQLite without C dependencies,
// so the PBX can be built without CGO for Windows, Linux and macOS.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a unique value is already taken.
var ErrConflict = errors.New("already exists")

// Store is the access to the database.
type Store struct {
	DB  *sql.DB
	now func() time.Time
}

// Open opens (or creates) the database and applies all migrations.
// path ":memory:" creates an in-memory database (for tests).
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path)
	if path == ":memory:" {
		dsn = "file::memory:"
	}
	dsn += "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_time_format=sqlite"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows only one writer. A single connection avoids
	// "database is locked" and is easily enough for a PBX.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	s := &Store{DB: db, now: func() time.Time { return time.Now().UTC() }}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// Now returns the current time in UTC (replaceable in tests).
func (s *Store) Now() time.Time { return s.now() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at DATETIME NOT NULL)`); err != nil {
		return err
	}
	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		version := strings.TrimSuffix(filepath.Base(f), ".sql")
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		body, err := migrationFS.ReadFile(f)
		if err != nil {
			return err
		}
		err = s.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, version, s.now())
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", version, err)
		}
	}
	return nil
}

// Tx runs fn in a transaction.
func (s *Store) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// isUnique detects violations of a UNIQUE index.
func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// nullTime turns *time.Time into a database value.
func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func timePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time.UTC()
	return &t
}

// --- settings ---

// GetSetting reads a value. If it is missing, def is returned.
func (s *Store) GetSetting(ctx context.Context, key, def string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	return v, err
}

// SetSetting writes a value.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings(key, value, created_at, updated_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, value, now, now)
	return err
}

// --- audit log ---

// AuditEntry is an entry in the audit log.
type AuditEntry struct {
	ID         int64     `json:"id"`
	Actor      string    `json:"actor" doc:"Who: user name or api-key:<name>"`
	Action     string    `json:"action" doc:"create, update, delete, login, ..."`
	Entity     string    `json:"entity" doc:"Affected area, e.g. extension"`
	EntityID   string    `json:"entity_id"`
	Details    string    `json:"details"`
	RemoteAddr string    `json:"remote_addr"`
	CreatedAt  time.Time `json:"created_at"`
}

// Audit writes an entry to the audit log.
func (s *Store) Audit(ctx context.Context, e AuditEntry) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO audit_log(actor, action, entity, entity_id, details, remote_addr, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, e.Actor, e.Action, e.Entity, e.EntityID, e.Details, e.RemoteAddr, now, now)
	return err
}

// ListAudit returns the latest entries.
func (s *Store) ListAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, actor, action, entity, entity_id, details, remote_addr, created_at
		FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Entity, &e.EntityID, &e.Details, &e.RemoteAddr, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DayStats are the numbers on the dashboard.
type DayStats struct {
	Extensions     int     `json:"extensions"`
	CallsToday     int     `json:"calls_today"`
	AnsweredToday  int     `json:"answered_today"`
	MissedToday    int     `json:"missed_today" doc:"Inbound calls today that nobody answered, without blocked callers"`
	AvgTalkSeconds float64 `json:"avg_talk_seconds" doc:"Average duration of answered calls today"`
	NewVoicemails  int     `json:"new_voicemails"`
	ActiveBans     int     `json:"active_bans"`
	Devices        int     `json:"devices"`
	// Hourly is the number of calls per hour of today (local time), 24 values.
	Hourly []int `json:"hourly"`
}

// Stats counts what the dashboard shows. since is the start of today.
func (s *Store) Stats(ctx context.Context, since time.Time) (DayStats, error) {
	var st DayStats
	q := func(dst any, query string, args ...any) error {
		return s.DB.QueryRowContext(ctx, query, args...).Scan(dst)
	}
	since = since.UTC()
	for _, x := range []struct {
		dst   *int
		query string
		args  []any
	}{
		{&st.Extensions, `SELECT COUNT(*) FROM extensions`, nil},
		{&st.CallsToday, `SELECT COUNT(*) FROM call_records WHERE started_at >= ?`, []any{since}},
		{&st.AnsweredToday, `SELECT COUNT(*) FROM call_records WHERE started_at >= ? AND result = 'answered'`, []any{since}},
		{&st.MissedToday, `SELECT COUNT(*) FROM call_records WHERE started_at >= ? AND ` + callMissed, []any{since}},
		{&st.NewVoicemails, `SELECT COUNT(*) FROM voicemails WHERE read = 0`, nil},
		{&st.ActiveBans, `SELECT COUNT(*) FROM bans WHERE lifted_at IS NULL AND (permanent = 1 OR banned_until > ?)`, []any{time.Now().UTC()}},
		{&st.Devices, `SELECT COUNT(*) FROM devices`, nil},
	} {
		if err := q(x.dst, x.query, x.args...); err != nil {
			return st, err
		}
	}
	var avg sql.NullFloat64
	if err := q(&avg, `SELECT AVG(duration_s) FROM call_records WHERE started_at >= ? AND result = 'answered'`, since); err != nil {
		return st, err
	}
	st.AvgTalkSeconds = avg.Float64
	st.Hourly = make([]int, 24)
	rows, err := s.DB.QueryContext(ctx, `SELECT started_at FROM call_records WHERE started_at >= ?`, since)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return st, err
		}
		st.Hourly[t.Local().Hour()]++
	}
	return st, rows.Err()
}
