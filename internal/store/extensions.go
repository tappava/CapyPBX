package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Extension is an extension.
type Extension struct {
	ID             int64
	Number         string
	Name           string
	Email          string
	Language       string
	SIPPasswordEnc string
	SIPHA1         string
	OutboundCID    string
	DND            bool
	HideNumber     bool   // outbound calls via a trunk withhold the caller number (CLIR)
	Record         string // call recording: default (global setting), always, never
	Enabled        bool
	Codecs         []string // order of the active codecs
	Forward        Forwarding
	TemplateID     *int64 // named configuration template for all phones of the extension
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Forwarding is an extension's call forwarding. The target is a dialable
// number (extension, group, chain or external with trunk prefix); empty = off.
type Forwarding struct {
	Always          string `json:"always" required:"false" doc:"Always forward"`
	Busy            string `json:"busy" required:"false" doc:"When busy"`
	NoAnswer        string `json:"no_answer" required:"false" doc:"When nobody answers"`
	NoAnswerSeconds int    `json:"no_answer_seconds" required:"false" minimum:"5" maximum:"300" doc:"After this many seconds"`
	Offline         string `json:"offline" required:"false" doc:"When no phone is registered"`
}

const extCols = `id, number, name, email, language, sip_password_enc, sip_ha1, outbound_cid, dnd, enabled, created_at, updated_at,
	forward_always, forward_busy, forward_noanswer, forward_noanswer_seconds, forward_offline, template_id, hide_number, record`

func scanExt(row interface{ Scan(...any) error }) (Extension, error) {
	var e Extension
	var tpl sql.NullInt64
	err := row.Scan(&e.ID, &e.Number, &e.Name, &e.Email, &e.Language, &e.SIPPasswordEnc, &e.SIPHA1,
		&e.OutboundCID, &e.DND, &e.Enabled, &e.CreatedAt, &e.UpdatedAt,
		&e.Forward.Always, &e.Forward.Busy, &e.Forward.NoAnswer, &e.Forward.NoAnswerSeconds, &e.Forward.Offline, &tpl, &e.HideNumber, &e.Record)
	if tpl.Valid {
		e.TemplateID = &tpl.Int64
	}
	return e, err
}

// ListExtensions returns all extensions, sorted by number.
func (s *Store) ListExtensions(ctx context.Context) ([]Extension, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+extCols+` FROM extensions ORDER BY length(number), number`)
	if err != nil {
		return nil, err
	}
	var out []Extension
	for rows.Next() {
		e, err := scanExt(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Codecs, err = s.codecs(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetExtension returns an extension by ID.
func (s *Store) GetExtension(ctx context.Context, id int64) (Extension, error) {
	e, err := scanExt(s.DB.QueryRowContext(ctx, `SELECT `+extCols+` FROM extensions WHERE id = ?`, id))
	return s.finishExt(ctx, e, err)
}

// GetExtensionByNumber returns an extension by number.
func (s *Store) GetExtensionByNumber(ctx context.Context, number string) (Extension, error) {
	e, err := scanExt(s.DB.QueryRowContext(ctx, `SELECT `+extCols+` FROM extensions WHERE number = ?`, number))
	return s.finishExt(ctx, e, err)
}

func (s *Store) finishExt(ctx context.Context, e Extension, err error) (Extension, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	e.Codecs, err = s.codecs(ctx, e.ID)
	return e, err
}

func (s *Store) codecs(ctx context.Context, extID int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT codec FROM codec_prefs WHERE extension_id = ? AND enabled = 1 ORDER BY position`, extID)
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

// CreateExtension creates an extension.
func (s *Store) CreateExtension(ctx context.Context, e *Extension) error {
	now := s.now()
	e.Record = recordMode(e.Record)
	return s.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO extensions(number, name, email, language, sip_password_enc, sip_ha1, outbound_cid, dnd, enabled, created_at, updated_at,
			forward_always, forward_busy, forward_noanswer, forward_noanswer_seconds, forward_offline, template_id, hide_number, record)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.Number, e.Name, e.Email, e.Language, e.SIPPasswordEnc, e.SIPHA1, e.OutboundCID, e.DND, e.Enabled, now, now,
			e.Forward.Always, e.Forward.Busy, e.Forward.NoAnswer, fwdSeconds(e.Forward.NoAnswerSeconds), e.Forward.Offline, nullID(e.TemplateID), e.HideNumber, recordMode(e.Record))
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		e.ID, _ = res.LastInsertId()
		e.CreatedAt, e.UpdatedAt = now, now
		return writeCodecs(ctx, tx, e.ID, e.Codecs, now)
	})
}

// UpdateExtension stores all fields of an extension.
func (s *Store) UpdateExtension(ctx context.Context, e *Extension) error {
	now := s.now()
	e.Record = recordMode(e.Record)
	return s.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE extensions SET number = ?, name = ?, email = ?, language = ?, sip_password_enc = ?, sip_ha1 = ?,
			outbound_cid = ?, dnd = ?, enabled = ?, updated_at = ?,
			forward_always = ?, forward_busy = ?, forward_noanswer = ?, forward_noanswer_seconds = ?, forward_offline = ?, template_id = ?, hide_number = ?, record = ? WHERE id = ?`,
			e.Number, e.Name, e.Email, e.Language, e.SIPPasswordEnc, e.SIPHA1, e.OutboundCID, e.DND, e.Enabled, now,
			e.Forward.Always, e.Forward.Busy, e.Forward.NoAnswer, fwdSeconds(e.Forward.NoAnswerSeconds), e.Forward.Offline, nullID(e.TemplateID), e.HideNumber, recordMode(e.Record), e.ID)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		e.UpdatedAt = now
		if _, err := tx.ExecContext(ctx, `DELETE FROM codec_prefs WHERE extension_id = ?`, e.ID); err != nil {
			return err
		}
		return writeCodecs(ctx, tx, e.ID, e.Codecs, now)
	})
}

func writeCodecs(ctx context.Context, tx *sql.Tx, extID int64, codecs []string, now time.Time) error {
	for i, c := range codecs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO codec_prefs(extension_id, codec, position, enabled, created_at, updated_at) VALUES(?, ?, ?, 1, ?, ?)`,
			extID, strings.ToLower(c), i, now, now); err != nil {
			return err
		}
	}
	return nil
}

// DeleteExtension deletes an extension.
func (s *Store) DeleteExtension(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM extensions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Device is a phone.
type Device struct {
	ID          int64
	ExtensionID *int64
	MAC         string
	Model       string
	Firmware    string
	UserAgent   string
	Transport   string
	LastIP      string
	LastSeenAt  *time.Time
	// provisioning
	ProvisionedAt *time.Time
	ProvisionIP   string
	Label         string
	TemplateID    *int64
}

// TouchDevice records the phone that last registered for an extension.
// Without a MAC (that comes with provisioning) one device is kept
// per extension and user agent.
func (s *Store) TouchDevice(ctx context.Context, extID int64, mac, userAgent, transport, ip string) error {
	now := s.now()
	model, firmware := parseUserAgent(userAgent)
	var id int64
	var err error
	if mac != "" {
		err = s.DB.QueryRowContext(ctx, `SELECT id FROM devices WHERE mac = ?`, mac).Scan(&id)
	} else {
		// A provisioned phone is known by MAC; it registers from the address it was provisioned from.
		err = s.DB.QueryRowContext(ctx, `SELECT id FROM devices WHERE extension_id = ? AND (user_agent = ? OR (mac <> '' AND provision_ip = ?)) ORDER BY mac <> '' DESC, id LIMIT 1`, extID, userAgent, ip).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.DB.ExecContext(ctx, `INSERT INTO devices(extension_id, mac, model, firmware, user_agent, transport, last_ip, last_seen_at, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, extID, mac, model, firmware, userAgent, transport, ip, now, now, now)
		return err
	}
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE devices SET extension_id = ?, model = ?, firmware = ?, user_agent = ?, transport = ?, last_ip = ?, last_seen_at = ?, updated_at = ? WHERE id = ?`,
		extID, model, firmware, userAgent, transport, ip, now, now, id)
	return err
}

// ListDevices returns all phones.
func (s *Store) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+deviceCols+` FROM devices ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// parseUserAgent splits e.g. "Yealink SIP-T46U 108.86.0.20" into model and firmware.
func parseUserAgent(ua string) (model, firmware string) {
	f := strings.Fields(ua)
	switch {
	case len(f) >= 3 && strings.EqualFold(f[0], "Yealink"):
		return strings.TrimPrefix(f[1], "SIP-"), f[2]
	case len(f) >= 2:
		return f[0], f[len(f)-1]
	case len(f) == 1:
		return f[0], ""
	}
	return "", ""
}

func fwdSeconds(n int) int {
	if n <= 0 {
		return 20
	}
	return n
}

// Recording choices of an extension.
const (
	RecordDefault = "default"
	RecordAlways  = "always"
	RecordNever   = "never"
)

func recordMode(m string) string {
	if m == RecordAlways || m == RecordNever {
		return m
	}
	return RecordDefault
}
