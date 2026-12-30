package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Sources of a prompt.
const (
	SourceUpload = "upload"
	SourcePhone  = "phone"
	SourceTTS    = "tts"
)

// PromptFile is a prompt in one language (without audio data).
type PromptFile struct {
	Language   string    `json:"language" enum:"de,en"`
	Source     string    `json:"source" enum:"upload,phone,tts" doc:"Uploaded, recorded on the phone (*98) or generated from text"`
	TTSText    string    `json:"tts_text,omitempty"`
	DurationMS int       `json:"duration_ms"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Prompt is a prompt with its files per language.
type Prompt struct {
	ID        int64        `json:"id" doc:"Also the number for recording on the phone (*98)"`
	Name      string       `json:"name" example:"Main menu greeting"`
	Usage     string       `json:"usage" doc:"What the prompt is meant for (free text)"`
	Files     []PromptFile `json:"files"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

func (s *Store) promptFiles(ctx context.Context, id int64) ([]PromptFile, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT language, source, tts_text, duration_ms, updated_at FROM prompt_files WHERE prompt_id = ? ORDER BY language`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PromptFile{}
	for rows.Next() {
		var f PromptFile
		if err := rows.Scan(&f.Language, &f.Source, &f.TTSText, &f.DurationMS, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListPrompts returns all prompts.
func (s *Store) ListPrompts(ctx context.Context) ([]Prompt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, usage, created_at, updated_at FROM prompts ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []Prompt{}
	for rows.Next() {
		var p Prompt
		if err := rows.Scan(&p.ID, &p.Name, &p.Usage, &p.CreatedAt, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	for i := range out {
		if out[i].Files, err = s.promptFiles(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetPrompt returns a prompt.
func (s *Store) GetPrompt(ctx context.Context, id int64) (Prompt, error) {
	var p Prompt
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, usage, created_at, updated_at FROM prompts WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Usage, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Files, err = s.promptFiles(ctx, id)
	return p, err
}

// SavePrompt creates a prompt or changes its name and usage.
func (s *Store) SavePrompt(ctx context.Context, p *Prompt) error {
	now := s.now()
	if p.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO prompts(name, usage, created_at, updated_at) VALUES(?, ?, ?, ?)`, p.Name, p.Usage, now, now)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		p.ID, _ = res.LastInsertId()
		p.CreatedAt, p.UpdatedAt, p.Files = now, now, []PromptFile{}
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE prompts SET name = ?, usage = ?, updated_at = ? WHERE id = ?`, p.Name, p.Usage, now, p.ID)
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

// DeletePrompt deletes a prompt with all files.
func (s *Store) DeletePrompt(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "prompts", id)
}

// PutPromptAudio stores the file of a language (WAV).
func (s *Store) PutPromptAudio(ctx context.Context, id int64, lang, source, ttsText string, durationMS int, wav []byte) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE prompts SET updated_at = ? WHERE id = ?`, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO prompt_files(prompt_id, language, source, tts_text, duration_ms, audio, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(prompt_id, language) DO UPDATE SET source = excluded.source, tts_text = excluded.tts_text,
			duration_ms = excluded.duration_ms, audio = excluded.audio, updated_at = excluded.updated_at`,
			id, lang, source, ttsText, durationMS, wav, now, now)
		return err
	})
}

// PromptAudio returns the WAV file of a language.
func (s *Store) PromptAudio(ctx context.Context, id int64, lang string) ([]byte, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, `SELECT audio FROM prompt_files WHERE prompt_id = ? AND language = ?`, id, lang).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// DeletePromptAudio removes the file of a language.
func (s *Store) DeletePromptAudio(ctx context.Context, id int64, lang string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM prompt_files WHERE prompt_id = ? AND language = ?`, id, lang)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PromptUsedBy names where a prompt is used (empty = nowhere).
func (s *Store) PromptUsedBy(ctx context.Context, id int64) (string, error) {
	for _, q := range []struct{ what, sql string }{
		{"queue", `SELECT name FROM queues WHERE welcome_prompt_id = ?`},
		{"ivr", `SELECT name FROM ivrs WHERE prompt_id = ? OR invalid_prompt_id = ?`},
		{"playlist", `SELECT name FROM playlists WHERE interject_prompt_id = ?`},
		{"mailbox", `SELECT number FROM mailboxes WHERE greeting_prompt_id = ?`},
	} {
		args := []any{id}
		if q.what == "ivr" {
			args = append(args, id)
		}
		var name string
		err := s.DB.QueryRowContext(ctx, q.sql, args...).Scan(&name)
		if err == nil {
			return q.what + ":" + name, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	return "", nil
}

// --- hold music ---

// PlaylistItem is a track of a playlist.
type PlaylistItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	DurationMS int    `json:"duration_ms"`
}

// Playlist is hold music made of several tracks.
type Playlist struct {
	ID                int64          `json:"id"`
	Name              string         `json:"name" example:"Standard"`
	Shuffle           bool           `json:"shuffle" doc:"Tracks in random order"`
	InterjectPromptID *int64         `json:"interject_prompt_id,omitempty" required:"false" doc:"Interjection prompt"`
	InterjectSeconds  int            `json:"interject_seconds" doc:"Interjection prompt every n seconds"`
	Items             []PlaylistItem `json:"items"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

func (s *Store) playlistItems(ctx context.Context, id int64) ([]PlaylistItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, duration_ms FROM playlist_items WHERE playlist_id = ? ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlaylistItem{}
	for rows.Next() {
		var it PlaylistItem
		if err := rows.Scan(&it.ID, &it.Name, &it.DurationMS); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

const playlistCols = `id, name, shuffle, interject_prompt_id, interject_seconds, created_at, updated_at`

func scanPlaylist(row interface{ Scan(...any) error }) (Playlist, error) {
	var p Playlist
	var inter sql.NullInt64
	err := row.Scan(&p.ID, &p.Name, &p.Shuffle, &inter, &p.InterjectSeconds, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if inter.Valid {
		p.InterjectPromptID = &inter.Int64
	}
	return p, err
}

// ListPlaylists returns all playlists.
func (s *Store) ListPlaylists(ctx context.Context) ([]Playlist, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+playlistCols+` FROM playlists ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []Playlist{}
	for rows.Next() {
		p, err := scanPlaylist(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	for i := range out {
		if out[i].Items, err = s.playlistItems(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetPlaylist returns a playlist.
func (s *Store) GetPlaylist(ctx context.Context, id int64) (Playlist, error) {
	p, err := scanPlaylist(s.DB.QueryRowContext(ctx, `SELECT `+playlistCols+` FROM playlists WHERE id = ?`, id))
	if err != nil {
		return p, err
	}
	p.Items, err = s.playlistItems(ctx, id)
	return p, err
}

// SavePlaylist creates or updates a playlist. The order of the
// tracks follows p.Items (only IDs count); missing tracks are deleted.
func (s *Store) SavePlaylist(ctx context.Context, p *Playlist, reorder bool) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if p.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO playlists(name, shuffle, interject_prompt_id, interject_seconds, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
				p.Name, p.Shuffle, nullID(p.InterjectPromptID), p.InterjectSeconds, now, now)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			p.ID, _ = res.LastInsertId()
			return nil
		}
		res, err := tx.ExecContext(ctx, `UPDATE playlists SET name = ?, shuffle = ?, interject_prompt_id = ?, interject_seconds = ?, updated_at = ? WHERE id = ?`,
			p.Name, p.Shuffle, nullID(p.InterjectPromptID), p.InterjectSeconds, now, p.ID)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if !reorder {
			return nil
		}
		keep := map[int64]bool{}
		for i, it := range p.Items {
			keep[it.ID] = true
			if _, err := tx.ExecContext(ctx, `UPDATE playlist_items SET position = ? WHERE id = ? AND playlist_id = ?`, i, it.ID, p.ID); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM playlist_items WHERE playlist_id = ?`, p.ID)
		if err != nil {
			return err
		}
		var drop []int64
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			if !keep[id] {
				drop = append(drop, id)
			}
		}
		rows.Close()
		for _, id := range drop {
			if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_items WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeletePlaylist deletes a playlist.
func (s *Store) DeletePlaylist(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "playlists", id)
}

// AddPlaylistItem appends a track.
func (s *Store) AddPlaylistItem(ctx context.Context, playlistID int64, name string, durationMS int, wav []byte) (PlaylistItem, error) {
	now := s.now()
	var pos int
	_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) + 1 FROM playlist_items WHERE playlist_id = ?`, playlistID).Scan(&pos)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO playlist_items(playlist_id, position, name, duration_ms, audio, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		playlistID, pos, name, durationMS, wav, now, now)
	if err != nil {
		return PlaylistItem{}, err
	}
	id, _ := res.LastInsertId()
	return PlaylistItem{ID: id, Name: name, DurationMS: durationMS}, nil
}

// PlaylistItemAudio returns the WAV file of a track.
func (s *Store) PlaylistItemAudio(ctx context.Context, playlistID, itemID int64) ([]byte, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, `SELECT audio FROM playlist_items WHERE id = ? AND playlist_id = ?`, itemID, playlistID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// PlaylistAudio returns all tracks of a playlist (WAV) in order.
func (s *Store) PlaylistAudio(ctx context.Context, id int64) ([][]byte, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT audio FROM playlist_items WHERE playlist_id = ? ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
