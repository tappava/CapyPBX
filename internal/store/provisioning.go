package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// --- devices (provisioning) ---

const deviceCols = `id, extension_id, mac, model, firmware, user_agent, transport, last_ip, last_seen_at, provisioned_at, provision_ip, label, template_id`

func scanDevice(sc interface{ Scan(...any) error }) (Device, error) {
	var d Device
	var ext, tpl sql.NullInt64
	var seen, prov sql.NullTime
	if err := sc.Scan(&d.ID, &ext, &d.MAC, &d.Model, &d.Firmware, &d.UserAgent, &d.Transport, &d.LastIP, &seen, &prov, &d.ProvisionIP, &d.Label, &tpl); err != nil {
		return d, err
	}
	if tpl.Valid {
		d.TemplateID = &tpl.Int64
	}
	if ext.Valid {
		d.ExtensionID = &ext.Int64
	}
	d.LastSeenAt = timePtr(seen)
	d.ProvisionedAt = timePtr(prov)
	return d, nil
}

// NormalizeMAC returns a MAC as 12 lowercase hex digits ("" if invalid).
func NormalizeMAC(mac string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(mac) {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
			b.WriteRune(r)
		case r == ':' || r == '-' || r == '.' || r == ' ':
		default:
			return ""
		}
	}
	if b.Len() != 12 {
		return ""
	}
	return b.String()
}

// GetDevice returns a device by ID.
func (s *Store) GetDevice(ctx context.Context, id int64) (Device, error) {
	d, err := scanDevice(s.DB.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// GetDeviceByMAC returns a device by MAC.
func (s *Store) GetDeviceByMAC(ctx context.Context, mac string) (Device, error) {
	d, err := scanDevice(s.DB.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE mac = ?`, mac))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// DevicesOf returns the devices assigned to an extension.
func (s *Store) DevicesOf(ctx context.Context, extID int64) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE extension_id = ? ORDER BY id`, extID)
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

// TouchProvisioning records a configuration download by a phone. Unknown
// MACs are created unassigned, so they show up in the web UI.
func (s *Store) TouchProvisioning(ctx context.Context, mac, model, firmware, userAgent, ip string) (Device, bool, error) {
	now := s.now()
	d, err := s.GetDeviceByMAC(ctx, mac)
	created := false
	switch {
	case errors.Is(err, ErrNotFound):
		created = true
		_, err = s.DB.ExecContext(ctx, `INSERT INTO devices(mac, model, firmware, user_agent, provision_ip, provisioned_at, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, mac, model, firmware, userAgent, ip, now, now, now)
	case err == nil:
		if model == "" {
			model = d.Model
		}
		if firmware == "" {
			firmware = d.Firmware
		}
		_, err = s.DB.ExecContext(ctx, `UPDATE devices SET model = ?, firmware = ?, provision_ip = ?, provisioned_at = ?, updated_at = ? WHERE id = ?`,
			model, firmware, ip, now, now, d.ID)
	}
	if err != nil {
		return Device{}, false, err
	}
	d, err = s.GetDeviceByMAC(ctx, mac)
	return d, created, err
}

// SaveDevice creates a device by MAC (ID 0) or updates assignment, model and label.
func (s *Store) SaveDevice(ctx context.Context, d *Device) error {
	now := s.now()
	if d.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO devices(extension_id, mac, model, label, template_id, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			nullID(d.ExtensionID), d.MAC, d.Model, d.Label, nullID(d.TemplateID), now, now)
		if err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return err
		}
		d.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE devices SET extension_id = ?, model = ?, label = ?, template_id = ?, updated_at = ? WHERE id = ?`,
		nullID(d.ExtensionID), d.Model, d.Label, nullID(d.TemplateID), now, d.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDevice removes a device.
func (s *Store) DeleteDevice(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM devices WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- BLF keys ---

// Key types.
const (
	KeyNone        = "none"
	KeyLine        = "line"
	KeyBLF         = "blf"
	KeySpeedDial   = "speed_dial"
	KeyVoicemail   = "voicemail"
	KeyDND         = "dnd"
	KeyGroupPickup = "group_pickup"
	KeyTransfer    = "transfer"
	KeyHold        = "hold"
	KeyConference  = "conference"
	KeyForward     = "forward"
	KeyDirectory   = "directory"
	KeyHistory     = "history"
	KeyPark        = "park" // parking slot: lights up while a call is parked there
)

// KeyTypes are all key types in the order the web UI offers them.
var KeyTypes = []string{KeyLine, KeyBLF, KeySpeedDial, KeyVoicemail, KeyDND, KeyGroupPickup, KeyTransfer,
	KeyHold, KeyConference, KeyForward, KeyPark, KeyDirectory, KeyHistory, KeyNone}

// KeyNeedsValue reports whether a key type needs a target (extension or number).
func KeyNeedsValue(t string) bool {
	return t == KeyBLF || t == KeySpeedDial || t == KeyForward || t == KeyPark
}

// BLFKey is a programmable key on the phone.
type BLFKey struct {
	Position int    `json:"position" minimum:"1" maximum:"100" doc:"1 = first line key"`
	Type     string `json:"type" enum:"line,blf,speed_dial,voicemail,dnd,group_pickup,transfer,hold,conference,forward,park,directory,history,none" doc:"line = own line, blf = status light with call/pickup/transfer, speed_dial = number, forward = call forwarding to a number, park = parking slot (lights up while a call is parked, a press parks the current call there or takes the parked call), none = empty (hides a key inherited from a template)"`
	Value    string `json:"value,omitempty" required:"false" maxLength:"64" example:"102" doc:"Extension (blf) or number (speed_dial)"`
	Label    string `json:"label,omitempty" required:"false" maxLength:"40" example:"Bob"`
}

// ListBLFKeys returns the keys of an extension, sorted by position.
func (s *Store) ListBLFKeys(ctx context.Context, extID int64) ([]BLFKey, error) {
	return s.listKeys(ctx, `SELECT position, type, value, label FROM blf_keys WHERE extension_id = ? ORDER BY position`, extID)
}

// ListTemplateKeys returns the keys of a named template, sorted by position.
func (s *Store) ListTemplateKeys(ctx context.Context, tplID int64) ([]BLFKey, error) {
	return s.listKeys(ctx, `SELECT position, type, value, label FROM template_keys WHERE template_id = ? ORDER BY position`, tplID)
}

func (s *Store) listKeys(ctx context.Context, query string, id int64) ([]BLFKey, error) {
	rows, err := s.DB.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BLFKey{}
	for rows.Next() {
		var k BLFKey
		if err := rows.Scan(&k.Position, &k.Type, &k.Value, &k.Label); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// SetBLFKeys replaces the keys of an extension.
func (s *Store) SetBLFKeys(ctx context.Context, extID int64, keys []BLFKey) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM blf_keys WHERE extension_id = ?`, extID); err != nil {
			return err
		}
		return insertKeys(ctx, tx, "blf_keys", "extension_id", extID, keys, s.now())
	})
}

func insertKeys(ctx context.Context, tx *sql.Tx, table, col string, id int64, keys []BLFKey, now time.Time) error {
	for _, k := range keys {
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+`(`+col+`, position, type, value, label, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			id, k.Position, k.Type, k.Value, k.Label, now, now); err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return err
		}
	}
	return nil
}

// --- firmware and templates ---

// Firmware is a firmware file for a phone model.
type Firmware struct {
	Model     string    `json:"model" example:"T46U"`
	FileName  string    `json:"file_name" example:"T46U-108.86.0.75.rom"`
	Version   string    `json:"version" example:"108.86.0.75"`
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ListFirmware returns all firmware entries.
func (s *Store) ListFirmware(ctx context.Context) ([]Firmware, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT model, file_name, version, size, updated_at FROM firmware ORDER BY model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Firmware{}
	for rows.Next() {
		var f Firmware
		if err := rows.Scan(&f.Model, &f.FileName, &f.Version, &f.Size, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetFirmware returns the firmware of a model.
func (s *Store) GetFirmware(ctx context.Context, model string) (Firmware, error) {
	var f Firmware
	err := s.DB.QueryRowContext(ctx, `SELECT model, file_name, version, size, updated_at FROM firmware WHERE model = ?`, model).
		Scan(&f.Model, &f.FileName, &f.Version, &f.Size, &f.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	return f, err
}

// SetFirmware stores the firmware entry of a model.
func (s *Store) SetFirmware(ctx context.Context, f Firmware) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO firmware(model, file_name, version, size, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(model) DO UPDATE SET file_name = excluded.file_name, version = excluded.version, size = excluded.size, updated_at = excluded.updated_at`,
		f.Model, f.FileName, f.Version, f.Size, now, now)
	return err
}

// DeleteFirmware removes the firmware entry of a model.
func (s *Store) DeleteFirmware(ctx context.Context, model string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM firmware WHERE model = ?`, model)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ProvisionExtra returns the additional configuration lines of a model ('*' = all).
func (s *Store) ProvisionExtra(ctx context.Context, model string) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT extra FROM provision_templates WHERE model = ?`, model).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetProvisionExtra stores the additional configuration lines of a model.
func (s *Store) SetProvisionExtra(ctx context.Context, model, extra string) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO provision_templates(model, extra, created_at, updated_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(model) DO UPDATE SET extra = excluded.extra, updated_at = excluded.updated_at`, model, extra, now, now)
	return err
}

// --- named configuration templates ---

// ConfigTemplate is a named set of extra configuration lines.
type ConfigTemplate struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name" example:"Reception"`
	Description string    `json:"description"`
	Model       string    `json:"model" example:"T46U" doc:"Model the key layout is drawn for (editor only; the template works on every model)"`
	Extra       string    `json:"extra" doc:"Lines in the form key = value"`
	Keys        []BLFKey  `json:"keys" doc:"Programmable keys; the keys of an extension override them position by position"`
	Devices     int       `json:"devices" readOnly:"true" doc:"Number of phones assigned to the template directly"`
	Extensions  int       `json:"extensions" readOnly:"true" doc:"Number of extensions using the template for all their phones"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const tplCols = `t.id, t.name, t.description, t.model, t.extra, (SELECT COUNT(*) FROM devices d WHERE d.template_id = t.id),
	(SELECT COUNT(*) FROM extensions e WHERE e.template_id = t.id), t.created_at, t.updated_at`

func scanTemplate(sc interface{ Scan(...any) error }) (ConfigTemplate, error) {
	var t ConfigTemplate
	err := sc.Scan(&t.ID, &t.Name, &t.Description, &t.Model, &t.Extra, &t.Devices, &t.Extensions, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

// ListTemplates returns all named templates by name.
func (s *Store) ListTemplates(ctx context.Context) ([]ConfigTemplate, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+tplCols+` FROM config_templates t ORDER BY t.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConfigTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].Keys, err = s.ListTemplateKeys(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetTemplate returns a named template with its keys.
func (s *Store) GetTemplate(ctx context.Context, id int64) (ConfigTemplate, error) {
	t, err := scanTemplate(s.DB.QueryRowContext(ctx, `SELECT `+tplCols+` FROM config_templates t WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	t.Keys, err = s.ListTemplateKeys(ctx, id)
	return t, err
}

// SaveTemplate creates (ID 0) or updates a named template. Keys == nil
// keeps the stored keys on update.
func (s *Store) SaveTemplate(ctx context.Context, t *ConfigTemplate) error {
	now := s.now()
	err := s.Tx(ctx, func(tx *sql.Tx) error {
		if t.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO config_templates(name, description, model, extra, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
				t.Name, t.Description, t.Model, t.Extra, now, now)
			if err != nil {
				return err
			}
			t.ID, _ = res.LastInsertId()
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE config_templates SET name = ?, description = ?, model = ?, extra = ?, updated_at = ? WHERE id = ?`,
				t.Name, t.Description, t.Model, t.Extra, now, t.ID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
		if t.Keys == nil {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM template_keys WHERE template_id = ?`, t.ID); err != nil {
			return err
		}
		return insertKeys(ctx, tx, "template_keys", "template_id", t.ID, t.Keys, now)
	})
	if err != nil && isUnique(err) {
		return ErrConflict
	}
	return err
}

// DeleteTemplate removes a named template; its phones keep working without it.
func (s *Store) DeleteTemplate(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM config_templates WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
