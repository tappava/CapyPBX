package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Mailbox is a voicemail box.
type Mailbox struct {
	ID               int64     `json:"id"`
	Number           string    `json:"number" example:"101" doc:"Extension number or own, directly dialable number"`
	Name             string    `json:"name"`
	ExtensionID      *int64    `json:"extension_id,omitempty" doc:"Belongs to this extension"`
	Enabled          bool      `json:"enabled" doc:"Calls go to voicemail when nobody answers"`
	HasPIN           bool      `json:"has_pin" doc:"A PIN for checking via *97 is set"`
	Email            string    `json:"email" doc:"New messages to this address"`
	AttachAudio      bool      `json:"attach_audio" doc:"Attach the recording as WAV to the email"`
	DeleteAfterEmail bool      `json:"delete_after_email" doc:"Delete after successful sending"`
	GreetingPromptID *int64    `json:"greeting_prompt_id,omitempty" doc:"Custom greeting (otherwise the default prompt)"`
	MaxSeconds       int       `json:"max_seconds" doc:"Maximum length of a message"`
	New              int       `json:"new" doc:"Unheard messages"`
	Total            int       `json:"total"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	PINHash string `json:"-"`
}

// Voicemail is a voicemail message (without audio data).
type Voicemail struct {
	ID           int64     `json:"id"`
	MailboxID    int64     `json:"mailbox_id"`
	CallerNumber string    `json:"caller_number"`
	CallerName   string    `json:"caller_name"`
	DurationS    int       `json:"duration_s"`
	Read         bool      `json:"read"`
	Emailed      bool      `json:"emailed"`
	CreatedAt    time.Time `json:"created_at"`
}

const mailboxCols = `m.id, m.number, m.name, m.extension_id, m.enabled, m.pin_hash, m.email, m.attach_audio, m.delete_after_email,
	m.greeting_prompt_id, m.max_seconds, m.created_at, m.updated_at,
	(SELECT COUNT(*) FROM voicemails v WHERE v.mailbox_id = m.id AND v.read = 0),
	(SELECT COUNT(*) FROM voicemails v WHERE v.mailbox_id = m.id)`

func scanMailbox(row interface{ Scan(...any) error }) (Mailbox, error) {
	var m Mailbox
	var ext, greet sql.NullInt64
	err := row.Scan(&m.ID, &m.Number, &m.Name, &ext, &m.Enabled, &m.PINHash, &m.Email, &m.AttachAudio, &m.DeleteAfterEmail,
		&greet, &m.MaxSeconds, &m.CreatedAt, &m.UpdatedAt, &m.New, &m.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	if ext.Valid {
		m.ExtensionID = &ext.Int64
	}
	if greet.Valid {
		m.GreetingPromptID = &greet.Int64
	}
	m.HasPIN = m.PINHash != ""
	return m, err
}

// ListMailboxes returns all voicemail boxes.
func (s *Store) ListMailboxes(ctx context.Context) ([]Mailbox, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+mailboxCols+` FROM mailboxes m ORDER BY m.number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Mailbox{}
	for rows.Next() {
		m, err := scanMailbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMailbox returns a voicemail box.
func (s *Store) GetMailbox(ctx context.Context, id int64) (Mailbox, error) {
	return scanMailbox(s.DB.QueryRowContext(ctx, `SELECT `+mailboxCols+` FROM mailboxes m WHERE m.id = ?`, id))
}

// GetMailboxByNumber finds a mailbox by number.
func (s *Store) GetMailboxByNumber(ctx context.Context, number string) (Mailbox, error) {
	return scanMailbox(s.DB.QueryRowContext(ctx, `SELECT `+mailboxCols+` FROM mailboxes m WHERE m.number = ?`, number))
}

// GetMailboxByExtension returns an extension's voicemail box.
func (s *Store) GetMailboxByExtension(ctx context.Context, extID int64) (Mailbox, error) {
	return scanMailbox(s.DB.QueryRowContext(ctx, `SELECT `+mailboxCols+` FROM mailboxes m WHERE m.extension_id = ?`, extID))
}

// SaveMailbox creates or updates. The PIN is only changed via SetMailboxPIN.
func (s *Store) SaveMailbox(ctx context.Context, m *Mailbox) error {
	now := s.now()
	if m.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO mailboxes(number, name, extension_id, enabled, pin_hash, email, attach_audio, delete_after_email,
			greeting_prompt_id, max_seconds, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.Number, m.Name, nullID(m.ExtensionID), m.Enabled, m.PINHash, m.Email, m.AttachAudio, m.DeleteAfterEmail,
			nullID(m.GreetingPromptID), m.MaxSeconds, now, now)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		m.ID, _ = res.LastInsertId()
		m.CreatedAt, m.UpdatedAt = now, now
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE mailboxes SET number = ?, name = ?, enabled = ?, email = ?, attach_audio = ?, delete_after_email = ?,
		greeting_prompt_id = ?, max_seconds = ?, updated_at = ? WHERE id = ?`,
		m.Number, m.Name, m.Enabled, m.Email, m.AttachAudio, m.DeleteAfterEmail, nullID(m.GreetingPromptID), m.MaxSeconds, now, m.ID)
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

// SetMailboxPIN sets the PIN hash ("" = no PIN).
func (s *Store) SetMailboxPIN(ctx context.Context, id int64, hash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE mailboxes SET pin_hash = ?, updated_at = ? WHERE id = ?`, hash, s.now(), id)
	return err
}

// SetMailboxGreeting sets the greeting prompt.
func (s *Store) SetMailboxGreeting(ctx context.Context, id int64, promptID *int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE mailboxes SET greeting_prompt_id = ?, updated_at = ? WHERE id = ?`, nullID(promptID), s.now(), id)
	return err
}

// DeleteMailbox deletes a voicemail box with all messages.
func (s *Store) DeleteMailbox(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "mailboxes", id)
}

// AddVoicemail stores a new message.
func (s *Store) AddVoicemail(ctx context.Context, v *Voicemail, wav []byte) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO voicemails(mailbox_id, caller_number, caller_name, duration_s, audio, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)`, v.MailboxID, v.CallerNumber, v.CallerName, v.DurationS, wav, now, now)
	if err != nil {
		return err
	}
	v.ID, _ = res.LastInsertId()
	v.CreatedAt = now
	return nil
}

// ListVoicemails returns messages (new first, then by time descending).
// mailboxID 0 = all.
func (s *Store) ListVoicemails(ctx context.Context, mailboxID int64) ([]Voicemail, error) {
	q := `SELECT id, mailbox_id, caller_number, caller_name, duration_s, read, emailed, created_at FROM voicemails`
	var args []any
	if mailboxID != 0 {
		q += ` WHERE mailbox_id = ?`
		args = append(args, mailboxID)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY read, created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Voicemail{}
	for rows.Next() {
		var v Voicemail
		if err := rows.Scan(&v.ID, &v.MailboxID, &v.CallerNumber, &v.CallerName, &v.DurationS, &v.Read, &v.Emailed, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVoicemail returns a message including audio.
func (s *Store) GetVoicemail(ctx context.Context, id int64) (Voicemail, []byte, error) {
	var v Voicemail
	var wav []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id, mailbox_id, caller_number, caller_name, duration_s, read, emailed, created_at, audio FROM voicemails WHERE id = ?`, id).
		Scan(&v.ID, &v.MailboxID, &v.CallerNumber, &v.CallerName, &v.DurationS, &v.Read, &v.Emailed, &v.CreatedAt, &wav)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil, ErrNotFound
	}
	return v, wav, err
}

// MarkVoicemail sets read/sent.
func (s *Store) MarkVoicemail(ctx context.Context, id int64, read, emailed *bool) error {
	now := s.now()
	if read != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE voicemails SET read = ?, updated_at = ? WHERE id = ?`, *read, now, id); err != nil {
			return err
		}
	}
	if emailed != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE voicemails SET emailed = ?, updated_at = ? WHERE id = ?`, *emailed, now, id); err != nil {
			return err
		}
	}
	return nil
}

// DeleteVoicemail deletes a message.
func (s *Store) DeleteVoicemail(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "voicemails", id)
}
