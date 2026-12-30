package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// User is an admin login for the web UI.
type User struct {
	ID           int64
	Username     string
	DisplayName  string
	PasswordHash string
	Language     string
	Role         string
	LastLoginAt  *time.Time
	CreatedAt    time.Time
}

const userCols = `id, username, display_name, password_hash, language, role, last_login_at, created_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var last sql.NullTime
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Language, &u.Role, &last, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	u.LastLoginAt = timePtr(last)
	return u, err
}

// CountUsers counts the admin logins.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser creates a login.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users(username, display_name, password_hash, language, role, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, u.PasswordHash, u.Language, u.Role, now, now)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	u.ID, _ = res.LastInsertId()
	u.CreatedAt = now
	return nil
}

// GetUserByName finds a login.
func (s *Store) GetUserByName(ctx context.Context, name string) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE username = ?`, name))
}

// GetUser finds a login by ID.
func (s *Store) GetUser(ctx context.Context, id int64) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// SetUserLanguage stores a login's language.
func (s *Store) SetUserLanguage(ctx context.Context, id int64, lang string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET language = ?, updated_at = ? WHERE id = ?`, lang, s.now(), id)
	return err
}

// SetUserPassword stores a new password hash.
func (s *Store) SetUserPassword(ctx context.Context, id int64, hash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, hash, s.now(), id)
	return err
}

// TouchLogin records the last login.
func (s *Store) TouchLogin(ctx context.Context, id int64) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
	return err
}

// --- sessions ---

// Session is a login session in the web UI.
type Session struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
}

// CreateSession stores a session (only the hash of the token).
func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, remote, ua string, expires time.Time) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, remote_addr, user_agent, expires_at, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		tokenHash, userID, remote, ua, expires, now, now)
	return err
}

// GetSession returns a valid session.
func (s *Store) GetSession(ctx context.Context, tokenHash string) (Session, error) {
	var se Session
	err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, expires_at FROM sessions WHERE token_hash = ? AND expires_at > ?`, tokenHash, s.now()).
		Scan(&se.ID, &se.UserID, &se.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return se, ErrNotFound
	}
	return se, err
}

// ExtendSession extends a session.
func (s *Store) ExtendSession(ctx context.Context, id int64, expires time.Time) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE sessions SET expires_at = ?, updated_at = ? WHERE id = ?`, expires, s.now(), id)
	return err
}

// DeleteSession logs out.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// PurgeSessions deletes expired sessions.
func (s *Store) PurgeSessions(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, s.now())
	return err
}

// --- API keys ---

// APIKey is a key for third-party software.
type APIKey struct {
	ID         int64
	Name       string
	Prefix     string
	KeyHash    string
	Scopes     []string
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

func scanKey(row interface{ Scan(...any) error }) (APIKey, error) {
	var k APIKey
	var scopes string
	var last, revoked sql.NullTime
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.KeyHash, &scopes, &last, &revoked, &k.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNotFound
	}
	if scopes != "" {
		k.Scopes = strings.Split(scopes, ",")
	}
	k.LastUsedAt, k.RevokedAt = timePtr(last), timePtr(revoked)
	return k, err
}

const keyCols = `id, name, prefix, key_hash, scopes, last_used_at, revoked_at, created_at`

// CreateAPIKey stores a key.
func (s *Store) CreateAPIKey(ctx context.Context, k *APIKey, createdBy int64) error {
	now := s.now()
	var by any
	if createdBy > 0 {
		by = createdBy
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO api_keys(name, prefix, key_hash, scopes, created_by, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		k.Name, k.Prefix, k.KeyHash, strings.Join(k.Scopes, ","), by, now, now)
	if err != nil {
		return err
	}
	k.ID, _ = res.LastInsertId()
	k.CreatedAt = now
	return nil
}

// GetAPIKeyByPrefix finds a key that is not revoked.
func (s *Store) GetAPIKeyByPrefix(ctx context.Context, prefix string) (APIKey, error) {
	return scanKey(s.DB.QueryRowContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE prefix = ? AND revoked_at IS NULL`, prefix))
}

// ListAPIKeys returns all keys.
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+keyCols+` FROM api_keys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeAPIKey revokes a key.
func (s *Store) RevokeAPIKey(ctx context.Context, id int64) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `UPDATE api_keys SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, now, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchAPIKey records the last use.
func (s *Store) TouchAPIKey(ctx context.Context, id int64) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
	return err
}

// ListUsers returns all logins by name.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY username COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUser changes display name, role and language.
func (s *Store) UpdateUser(ctx context.Context, u User) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET display_name = ?, role = ?, language = ?, updated_at = ? WHERE id = ?`,
		u.DisplayName, u.Role, u.Language, s.now(), u.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUser removes a login (its sessions go with it).
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSessionsOf ends all sessions of a login.
func (s *Store) DeleteSessionsOf(ctx context.Context, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}
