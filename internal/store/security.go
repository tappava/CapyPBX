package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// BanRule describes when an area bans.
type BanRule struct {
	ID            int64  `json:"id"`
	Scope         string `json:"scope" doc:"sip, web, api or voicemail"`
	MaxAttempts   int    `json:"max_attempts" doc:"Failed attempts until the ban"`
	WindowSeconds int    `json:"window_seconds" doc:"Time window in which failed attempts count"`
	BanSeconds    int    `json:"ban_seconds" doc:"Duration of the first ban; each further one doubles"`
	MaxBanSeconds int    `json:"max_ban_seconds" doc:"Maximum ban duration"`
	Enabled       bool   `json:"enabled"`
}

// DefaultBanRules apply to a fresh installation.
var DefaultBanRules = []BanRule{
	{Scope: "sip", MaxAttempts: 5, WindowSeconds: 600, BanSeconds: 900, MaxBanSeconds: 7 * 86400, Enabled: true},
	{Scope: "web", MaxAttempts: 5, WindowSeconds: 600, BanSeconds: 900, MaxBanSeconds: 7 * 86400, Enabled: true},
	{Scope: "api", MaxAttempts: 10, WindowSeconds: 600, BanSeconds: 900, MaxBanSeconds: 7 * 86400, Enabled: true},
	{Scope: "voicemail", MaxAttempts: 3, WindowSeconds: 600, BanSeconds: 1800, MaxBanSeconds: 7 * 86400, Enabled: true},
}

// ListBanRules returns the rules and creates missing ones with defaults.
func (s *Store) ListBanRules(ctx context.Context) ([]BanRule, error) {
	now := s.now()
	for _, r := range DefaultBanRules {
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO ban_rules(scope, max_attempts, window_seconds, ban_seconds, max_ban_seconds, enabled, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, r.Scope, r.MaxAttempts, r.WindowSeconds, r.BanSeconds, r.MaxBanSeconds, r.Enabled, now, now); err != nil {
			return nil, err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, scope, max_attempts, window_seconds, ban_seconds, max_ban_seconds, enabled FROM ban_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BanRule
	for rows.Next() {
		var r BanRule
		if err := rows.Scan(&r.ID, &r.Scope, &r.MaxAttempts, &r.WindowSeconds, &r.BanSeconds, &r.MaxBanSeconds, &r.Enabled); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateBanRule stores a rule.
func (s *Store) UpdateBanRule(ctx context.Context, r BanRule) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE ban_rules SET max_attempts = ?, window_seconds = ?, ban_seconds = ?, max_ban_seconds = ?, enabled = ?, updated_at = ? WHERE scope = ?`,
		r.MaxAttempts, r.WindowSeconds, r.BanSeconds, r.MaxBanSeconds, r.Enabled, s.now(), r.Scope)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Ban is a ban.
type Ban struct {
	ID          int64
	IP          string
	Scope       string
	Reason      string
	Attempts    int
	Strikes     int
	Permanent   bool
	BannedUntil *time.Time
	LiftedAt    *time.Time
	LiftedBy    string
	CreatedAt   time.Time
}

const banCols = `id, ip, scope, reason, attempts, strikes, permanent, banned_until, lifted_at, lifted_by, created_at`

func scanBan(row interface{ Scan(...any) error }) (Ban, error) {
	var b Ban
	var until, lifted sql.NullTime
	err := row.Scan(&b.ID, &b.IP, &b.Scope, &b.Reason, &b.Attempts, &b.Strikes, &b.Permanent, &until, &lifted, &b.LiftedBy, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	b.BannedUntil, b.LiftedAt = timePtr(until), timePtr(lifted)
	return b, err
}

// InsertBan stores a new ban.
func (s *Store) InsertBan(ctx context.Context, b *Ban) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO bans(ip, scope, reason, attempts, strikes, permanent, banned_until, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, b.IP, b.Scope, b.Reason, b.Attempts, b.Strikes, b.Permanent, nullTime(b.BannedUntil), now, now)
	if err != nil {
		return err
	}
	b.ID, _ = res.LastInsertId()
	b.CreatedAt = now
	return nil
}

// ActiveBans returns all bans currently in effect.
func (s *Store) ActiveBans(ctx context.Context) ([]Ban, error) {
	return s.queryBans(ctx, `SELECT `+banCols+` FROM bans WHERE lifted_at IS NULL AND (permanent = 1 OR banned_until > ?) ORDER BY id DESC`, s.now())
}

// RecentBans returns the latest bans including expired ones.
func (s *Store) RecentBans(ctx context.Context, limit int) ([]Ban, error) {
	return s.queryBans(ctx, `SELECT `+banCols+` FROM bans ORDER BY id DESC LIMIT ?`, limit)
}

// StrikesFor counts how often an IP has been banned already.
func (s *Store) StrikesFor(ctx context.Context, ip string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(strikes), 0) FROM bans WHERE ip = ?`, ip).Scan(&n)
	return n, err
}

func (s *Store) queryBans(ctx context.Context, q string, args ...any) ([]Ban, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ban{}
	for rows.Next() {
		b, err := scanBan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBan returns a ban.
func (s *Store) GetBan(ctx context.Context, id int64) (Ban, error) {
	return scanBan(s.DB.QueryRowContext(ctx, `SELECT `+banCols+` FROM bans WHERE id = ?`, id))
}

// LiftBansForIP lifts all active bans of an IP.
func (s *Store) LiftBansForIP(ctx context.Context, ip, by string) (int64, error) {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `UPDATE bans SET lifted_at = ?, lifted_by = ?, updated_at = ? WHERE ip = ? AND lifted_at IS NULL`, now, by, now, ip)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MakeBanPermanent makes a ban permanent.
func (s *Store) MakeBanPermanent(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE bans SET permanent = 1, banned_until = NULL, lifted_at = NULL, updated_at = ? WHERE id = ?`, s.now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AllowEntry is a network that is never banned.
type AllowEntry struct {
	ID        int64     `json:"id"`
	CIDR      string    `json:"cidr" example:"192.168.1.0/24"`
	Note      string    `json:"note" example:"Office LAN"`
	CreatedAt time.Time `json:"created_at"`
}

// ListAllow returns the allowlist.
func (s *Store) ListAllow(ctx context.Context) ([]AllowEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, cidr, note, created_at FROM ban_allowlist ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AllowEntry{}
	for rows.Next() {
		var a AllowEntry
		if err := rows.Scan(&a.ID, &a.CIDR, &a.Note, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAllow adds a network.
func (s *Store) AddAllow(ctx context.Context, a *AllowEntry) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ban_allowlist(cidr, note, created_at, updated_at) VALUES(?, ?, ?, ?)`, a.CIDR, a.Note, now, now)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	a.CreatedAt = now
	return nil
}

// DeleteAllow removes a network.
func (s *Store) DeleteAllow(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM ban_allowlist WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- call logs ---

// CallRecord is an entry of the call log.
type CallRecord struct {
	ID         int64      `json:"id"`
	CallID     string     `json:"call_id"`
	Direction  string     `json:"direction" enum:"internal,inbound,outbound"`
	FromNumber string     `json:"from_number"`
	FromName   string     `json:"from_name"`
	ToNumber   string     `json:"to_number"`
	ToName     string     `json:"to_name"`
	TrunkID    *int64     `json:"trunk_id,omitempty"`
	Path       string     `json:"path"`
	Codec      string     `json:"codec"`
	Result     string     `json:"result" enum:"answered,busy,no_answer,cancelled,failed,rejected,blocked"`
	StartedAt  time.Time  `json:"started_at"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	EndedAt    *time.Time `json:"ended_at,omitempty"`
	DurationS  int        `json:"duration_s" doc:"Call duration from answer in seconds"`
	Recording  string     `json:"-"`
	Recorded   bool       `json:"recorded" doc:"A recording of the call exists"`
}

// InsertCallRecord stores a finished call.
func (s *Store) InsertCallRecord(ctx context.Context, c *CallRecord) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO call_records(call_id, direction, from_number, from_name, to_number, to_name, trunk_id, path, codec, result, started_at, answered_at, ended_at, duration_s, recording, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.CallID, c.Direction, c.FromNumber, c.FromName, c.ToNumber, c.ToName, nullID(c.TrunkID), c.Path, c.Codec, c.Result,
		c.StartedAt, nullTime(c.AnsweredAt), nullTime(c.EndedAt), c.DurationS, c.Recording, now, now)
	if err != nil {
		return err
	}
	c.ID, _ = res.LastInsertId()
	return nil
}

// callMissed is the SQL condition for missed calls: calls from outside that
// nobody answered. Calls turned away by the block list do not count.
const callMissed = `direction = 'inbound' AND result NOT IN ('answered', 'blocked')`

// CallFilter narrows the call log; zero values do not filter.
type CallFilter struct {
	Number    string    // exactly this caller or called number
	Search    string    // part of a number or name
	Direction string    // internal, inbound, outbound
	Answered  bool      // only answered calls
	Missed    bool      // only missed calls
	Recorded  bool      // only calls with a recording
	Since     time.Time // only calls that started at or after this time
	Limit     int
}

// ListCallRecords returns the latest calls, optionally for one number.
func (s *Store) ListCallRecords(ctx context.Context, number string, limit int) ([]CallRecord, error) {
	return s.FindCallRecords(ctx, CallFilter{Number: number, Limit: limit})
}

// FindCallRecords returns the latest calls that match the filter.
func (s *Store) FindCallRecords(ctx context.Context, f CallFilter) ([]CallRecord, error) {
	q := `SELECT id, call_id, direction, from_number, from_name, to_number, to_name, trunk_id, path, codec, result, started_at, answered_at, ended_at, duration_s, recording FROM call_records`
	args := []any{}
	var where []string
	if f.Number != "" {
		where = append(where, `(from_number = ? OR to_number = ?)`)
		args = append(args, f.Number, f.Number)
	}
	if f.Search != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Search) + "%"
		where = append(where, `(from_number LIKE ? ESCAPE '\' OR from_name LIKE ? ESCAPE '\' OR to_number LIKE ? ESCAPE '\' OR to_name LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	if f.Direction != "" {
		where = append(where, `direction = ?`)
		args = append(args, f.Direction)
	}
	if f.Answered {
		where = append(where, `result = 'answered'`)
	}
	if f.Missed {
		where = append(where, callMissed)
	}
	if f.Recorded {
		where = append(where, `recording <> ''`)
	}
	if !f.Since.IsZero() {
		where = append(where, `started_at >= ?`)
		args = append(args, f.Since.UTC())
	}
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, ` AND `)
	}
	q += ` ORDER BY started_at DESC, id DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CallRecord{}
	for rows.Next() {
		var c CallRecord
		var ans, end sql.NullTime
		var trunk sql.NullInt64
		if err := rows.Scan(&c.ID, &c.CallID, &c.Direction, &c.FromNumber, &c.FromName, &c.ToNumber, &c.ToName, &trunk, &c.Path, &c.Codec, &c.Result, &c.StartedAt, &ans, &end, &c.DurationS, &c.Recording); err != nil {
			return nil, err
		}
		c.AnsweredAt, c.EndedAt = timePtr(ans), timePtr(end)
		c.Recorded = c.Recording != ""
		if trunk.Valid {
			c.TrunkID = &trunk.Int64
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
