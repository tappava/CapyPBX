package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

// --- trunks ---

// Trunk is a SIP account with a provider.
type Trunk struct {
	ID             int64
	Name           string
	Host           string
	Port           int
	Transport      string
	Username       string
	AuthUsername   string
	PasswordEnc    string
	FromDomain     string
	Register       bool
	RegisterExpiry int
	Channels       int
	BaseNumber     string
	DefaultCID     string
	CountryCode    string
	AreaCode       string
	NumberFormat   string
	CIDPrefix      string
	Enabled        bool
	Codecs         []string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const trunkCols = `id, name, host, port, transport, username, auth_username, password_enc, from_domain, register, register_expiry,
	channels, base_number, default_cid, country_code, area_code, number_format, cid_prefix, enabled, created_at, updated_at`

func scanTrunk(row interface{ Scan(...any) error }) (Trunk, error) {
	var t Trunk
	err := row.Scan(&t.ID, &t.Name, &t.Host, &t.Port, &t.Transport, &t.Username, &t.AuthUsername, &t.PasswordEnc, &t.FromDomain,
		&t.Register, &t.RegisterExpiry, &t.Channels, &t.BaseNumber, &t.DefaultCID, &t.CountryCode, &t.AreaCode, &t.NumberFormat,
		&t.CIDPrefix, &t.Enabled, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *Store) trunkCodecs(ctx context.Context, id int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT codec FROM codec_prefs WHERE trunk_id = ? AND enabled = 1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListTrunks returns all trunks.
func (s *Store) ListTrunks(ctx context.Context) ([]Trunk, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+trunkCols+` FROM trunks ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var out []Trunk
	for rows.Next() {
		t, err := scanTrunk(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	rows.Close()
	for i := range out {
		if out[i].Codecs, err = s.trunkCodecs(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, rows.Err()
}

// GetTrunk returns a trunk.
func (s *Store) GetTrunk(ctx context.Context, id int64) (Trunk, error) {
	t, err := scanTrunk(s.DB.QueryRowContext(ctx, `SELECT `+trunkCols+` FROM trunks WHERE id = ?`, id))
	if err != nil {
		return t, err
	}
	t.Codecs, err = s.trunkCodecs(ctx, id)
	return t, err
}

func writeTrunkCodecs(ctx context.Context, tx *sql.Tx, id int64, codecs []string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM codec_prefs WHERE trunk_id = ?`, id); err != nil {
		return err
	}
	for i, c := range codecs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO codec_prefs(trunk_id, codec, position, enabled, created_at, updated_at) VALUES(?, ?, ?, 1, ?, ?)`,
			id, strings.ToLower(c), i, now, now); err != nil {
			return err
		}
	}
	return nil
}

// SaveTrunk creates a trunk (ID 0) or updates it.
func (s *Store) SaveTrunk(ctx context.Context, t *Trunk) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		args := []any{t.Name, t.Host, t.Port, t.Transport, t.Username, t.AuthUsername, t.PasswordEnc, t.FromDomain, t.Register, t.RegisterExpiry,
			t.Channels, t.BaseNumber, t.DefaultCID, t.CountryCode, t.AreaCode, t.NumberFormat, t.CIDPrefix, t.Enabled, now}
		if t.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO trunks(name, host, port, transport, username, auth_username, password_enc, from_domain, register,
				register_expiry, channels, base_number, default_cid, country_code, area_code, number_format, cid_prefix, enabled, updated_at, created_at)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, now)...)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			t.ID, _ = res.LastInsertId()
			t.CreatedAt = now
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE trunks SET name = ?, host = ?, port = ?, transport = ?, username = ?, auth_username = ?, password_enc = ?,
				from_domain = ?, register = ?, register_expiry = ?, channels = ?, base_number = ?, default_cid = ?, country_code = ?, area_code = ?,
				number_format = ?, cid_prefix = ?, enabled = ?, updated_at = ? WHERE id = ?`, append(args, t.ID)...)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
		t.UpdatedAt = now
		return writeTrunkCodecs(ctx, tx, t.ID, t.Codecs, now)
	})
}

// DeleteTrunk deletes a trunk together with its routes.
func (s *Store) DeleteTrunk(ctx context.Context, id int64) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM codec_prefs WHERE trunk_id = ?`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM trunks WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// --- outbound routes ---

// OutboundRoute: a prefix selects the trunk.
type OutboundRoute struct {
	ID              int64  `json:"id"`
	Name            string `json:"name" example:"Outside line"`
	Prefix          string `json:"prefix" example:"0" doc:"Prefix the user dials before the number"`
	StripPrefix     bool   `json:"strip_prefix" doc:"Remove the prefix before dialing on"`
	TrunkID         int64  `json:"trunk_id"`
	FallbackTrunkID *int64 `json:"fallback_trunk_id,omitempty" doc:"Fallback trunk on failure"`
	Position        int    `json:"position"`
	Enabled         bool   `json:"enabled"`
}

// ListOutboundRoutes returns all outbound routes.
func (s *Store) ListOutboundRoutes(ctx context.Context) ([]OutboundRoute, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, prefix, strip_prefix, trunk_id, fallback_trunk_id, position, enabled FROM outbound_routes ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OutboundRoute{}
	for rows.Next() {
		var r OutboundRoute
		var fb sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Name, &r.Prefix, &r.StripPrefix, &r.TrunkID, &fb, &r.Position, &r.Enabled); err != nil {
			return nil, err
		}
		if fb.Valid {
			r.FallbackTrunkID = &fb.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveOutboundRoute creates or updates.
func (s *Store) SaveOutboundRoute(ctx context.Context, r *OutboundRoute) error {
	now := s.now()
	var fb any
	if r.FallbackTrunkID != nil {
		fb = *r.FallbackTrunkID
	}
	if r.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO outbound_routes(name, prefix, strip_prefix, trunk_id, fallback_trunk_id, position, enabled, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.Name, r.Prefix, r.StripPrefix, r.TrunkID, fb, r.Position, r.Enabled, now, now)
		if err != nil {
			return fkErr(err)
		}
		r.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE outbound_routes SET name = ?, prefix = ?, strip_prefix = ?, trunk_id = ?, fallback_trunk_id = ?, position = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		r.Name, r.Prefix, r.StripPrefix, r.TrunkID, fb, r.Position, r.Enabled, now, r.ID)
	if err != nil {
		return fkErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrReference: refers to something that does not exist.
var ErrReference = errors.New("invalid reference")

func fkErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return ErrReference
	}
	return err
}

// DeleteOutboundRoute deletes a route.
func (s *Store) DeleteOutboundRoute(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "outbound_routes", id)
}

func (s *Store) deleteByID(ctx context.Context, table string, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- inbound routes ---

// InboundRoute: a number or extension suffix points to a target.
type InboundRoute struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	TrunkID            *int64 `json:"trunk_id,omitempty" doc:"Only for this trunk; empty = all"`
	Number             string `json:"number" example:"25" doc:"Full number, extension suffix of the trunk's base number, or * for everything else"`
	TargetType         string `json:"target_type" enum:"extension,group,chain" doc:"Kind of target"`
	Target             string `json:"target" example:"101"`
	OffhoursTargetType string `json:"offhours_target_type,omitempty" enum:"extension,group,chain,"`
	OffhoursTarget     string `json:"offhours_target,omitempty" doc:"Target outside the schedule's hours"`
	ScheduleID         *int64 `json:"schedule_id,omitempty"`
	Enabled            bool   `json:"enabled"`
}

// ListInboundRoutes returns all inbound routes.
func (s *Store) ListInboundRoutes(ctx context.Context) ([]InboundRoute, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, trunk_id, number, target_type, target, offhours_target_type, offhours_target, schedule_id, enabled
		FROM inbound_routes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboundRoute{}
	for rows.Next() {
		var r InboundRoute
		var trunk, sched sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Name, &trunk, &r.Number, &r.TargetType, &r.Target, &r.OffhoursTargetType, &r.OffhoursTarget, &sched, &r.Enabled); err != nil {
			return nil, err
		}
		if trunk.Valid {
			r.TrunkID = &trunk.Int64
		}
		if sched.Valid {
			r.ScheduleID = &sched.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func nullID(p *int64) any {
	if p == nil || *p == 0 {
		return nil
	}
	return *p
}

// SaveInboundRoute creates or updates.
func (s *Store) SaveInboundRoute(ctx context.Context, r *InboundRoute) error {
	now := s.now()
	if r.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO inbound_routes(name, trunk_id, number, target_type, target, offhours_target_type, offhours_target, schedule_id, enabled, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.Name, nullID(r.TrunkID), r.Number, r.TargetType, r.Target, r.OffhoursTargetType, r.OffhoursTarget, nullID(r.ScheduleID), r.Enabled, now, now)
		if err != nil {
			return fkErr(err)
		}
		r.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE inbound_routes SET name = ?, trunk_id = ?, number = ?, target_type = ?, target = ?, offhours_target_type = ?, offhours_target = ?,
		schedule_id = ?, enabled = ?, updated_at = ? WHERE id = ?`, r.Name, nullID(r.TrunkID), r.Number, r.TargetType, r.Target, r.OffhoursTargetType, r.OffhoursTarget,
		nullID(r.ScheduleID), r.Enabled, now, r.ID)
	if err != nil {
		return fkErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteInboundRoute deletes a route.
func (s *Store) DeleteInboundRoute(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "inbound_routes", id)
}

// --- schedules ---

// Schedule is a schedule (opening hours and holidays) as JSON.
type Schedule struct {
	ID            int64
	Name          string
	Rules         string
	Holidays      string
	Timezone      string
	HolidayRegion string // e.g. DE-BY: public holidays count as closed
}

// ListSchedules returns all schedules.
func (s *Store) ListSchedules(ctx context.Context) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, rules, holidays, timezone, holiday_region FROM schedules ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Schedule{}
	for rows.Next() {
		var sc Schedule
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Rules, &sc.Holidays, &sc.Timezone, &sc.HolidayRegion); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// GetSchedule returns a schedule.
func (s *Store) GetSchedule(ctx context.Context, id int64) (Schedule, error) {
	var sc Schedule
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, rules, holidays, timezone, holiday_region FROM schedules WHERE id = ?`, id).Scan(&sc.ID, &sc.Name, &sc.Rules, &sc.Holidays, &sc.Timezone, &sc.HolidayRegion)
	if errors.Is(err, sql.ErrNoRows) {
		return sc, ErrNotFound
	}
	return sc, err
}

// SaveSchedule creates or updates.
func (s *Store) SaveSchedule(ctx context.Context, sc *Schedule) error {
	now := s.now()
	if sc.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO schedules(name, rules, holidays, timezone, holiday_region, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			sc.Name, sc.Rules, sc.Holidays, sc.Timezone, sc.HolidayRegion, now, now)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		sc.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE schedules SET name = ?, rules = ?, holidays = ?, timezone = ?, holiday_region = ?, updated_at = ? WHERE id = ?`,
		sc.Name, sc.Rules, sc.Holidays, sc.Timezone, sc.HolidayRegion, now, sc.ID)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSchedule deletes a schedule.
func (s *Store) DeleteSchedule(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "schedules", id)
}

// --- permissions ---

// Permissions are an extension's dialing permissions.
type Permissions struct {
	Internal      bool    `json:"internal" doc:"Internal calls"`
	National      bool    `json:"national" doc:"Domestic landline"`
	Mobile        bool    `json:"mobile" doc:"Mobile"`
	International bool    `json:"international" doc:"International"`
	Special       bool    `json:"special" doc:"Premium numbers (0900, 0137, 118xx ...)"`
	AllowedTrunks []int64 `json:"allowed_trunks" doc:"Allowed trunks; empty = all"`
}

// DefaultPermissions apply as long as nothing is stored.
var DefaultPermissions = Permissions{Internal: true, National: true, Mobile: true, AllowedTrunks: []int64{}}

// GetPermissions returns an extension's permissions.
func (s *Store) GetPermissions(ctx context.Context, extID int64) (Permissions, error) {
	var p Permissions
	var trunks string
	err := s.DB.QueryRowContext(ctx, `SELECT allow_internal, allow_national, allow_mobile, allow_international, allow_special, allowed_trunks
		FROM call_permissions WHERE extension_id = ?`, extID).Scan(&p.Internal, &p.National, &p.Mobile, &p.International, &p.Special, &trunks)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultPermissions, nil
	}
	p.AllowedTrunks = []int64{}
	for _, part := range strings.Split(trunks, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
			p.AllowedTrunks = append(p.AllowedTrunks, id)
		}
	}
	return p, err
}

// SetPermissions stores an extension's permissions.
func (s *Store) SetPermissions(ctx context.Context, extID int64, p Permissions) error {
	now := s.now()
	ids := make([]string, len(p.AllowedTrunks))
	for i, id := range p.AllowedTrunks {
		ids[i] = strconv.FormatInt(id, 10)
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO call_permissions(extension_id, allow_internal, allow_national, allow_mobile, allow_international, allow_special, allowed_trunks, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(extension_id) DO UPDATE SET allow_internal = excluded.allow_internal, allow_national = excluded.allow_national,
		allow_mobile = excluded.allow_mobile, allow_international = excluded.allow_international, allow_special = excluded.allow_special,
		allowed_trunks = excluded.allowed_trunks, updated_at = excluded.updated_at`,
		extID, p.Internal, p.National, p.Mobile, p.International, p.Special, strings.Join(ids, ","), now, now)
	return fkErr(err)
}
