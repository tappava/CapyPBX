package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Actions for a blocked caller.
const (
	BlockReject   = "reject"   // SIP 603 Decline, nothing rings
	BlockAnnounce = "announce" // answer, play "this line does not accept your call", hang up
	BlockTarget   = "target"   // send the call to a target (e.g. a mailbox)
)

// BlockEntry is a caller on the block list.
type BlockEntry struct {
	ID         int64      `json:"id"`
	Pattern    string     `json:"pattern" example:"+49900*" doc:"Number, or the start of numbers followed by *"`
	Action     string     `json:"action" enum:"reject,announce,target"`
	TargetType string     `json:"target_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"For action target"`
	Target     string     `json:"target,omitempty" required:"false"`
	Note       string     `json:"note,omitempty" required:"false" maxLength:"200"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty" required:"false" doc:"The entry stops applying after this time; empty = never"`
	Hits       int        `json:"hits" doc:"Calls turned away so far"`
	LastHitAt  *time.Time `json:"last_hit_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

const blockCols = `id, pattern, action, target_type, target, note, expires_at, hits, last_hit_at, created_at, updated_at`

func scanBlock(sc interface{ Scan(...any) error }) (BlockEntry, error) {
	var b BlockEntry
	var exp, last sql.NullTime
	err := sc.Scan(&b.ID, &b.Pattern, &b.Action, &b.TargetType, &b.Target, &b.Note, &exp, &b.Hits, &last, &b.CreatedAt, &b.UpdatedAt)
	b.ExpiresAt, b.LastHitAt = timePtr(exp), timePtr(last)
	return b, err
}

// ListBlockEntries returns the block list, newest first.
func (s *Store) ListBlockEntries(ctx context.Context) ([]BlockEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+blockCols+` FROM blocklist ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlockEntry{}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBlockEntry returns one entry.
func (s *Store) GetBlockEntry(ctx context.Context, id int64) (BlockEntry, error) {
	b, err := scanBlock(s.DB.QueryRowContext(ctx, `SELECT `+blockCols+` FROM blocklist WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

// CreateBlockEntry adds an entry (ErrConflict if the pattern exists).
func (s *Store) CreateBlockEntry(ctx context.Context, b *BlockEntry) error {
	now := s.now()
	if b.Action == "" {
		b.Action = BlockReject
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO blocklist(pattern, action, target_type, target, note, expires_at, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, b.Pattern, b.Action, b.TargetType, b.Target, b.Note, nullTime(b.ExpiresAt), now, now)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	b.ID, _ = res.LastInsertId()
	b.CreatedAt, b.UpdatedAt = now, now
	return nil
}

// UpdateBlockEntry stores the editable fields.
func (s *Store) UpdateBlockEntry(ctx context.Context, b *BlockEntry) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `UPDATE blocklist SET pattern = ?, action = ?, target_type = ?, target = ?, note = ?, expires_at = ?, updated_at = ? WHERE id = ?`,
		b.Pattern, b.Action, b.TargetType, b.Target, b.Note, nullTime(b.ExpiresAt), now, b.ID)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	b.UpdatedAt = now
	return nil
}

// DeleteBlockEntry removes an entry.
func (s *Store) DeleteBlockEntry(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM blocklist WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ActiveBlockEntries returns the entries that have not expired.
func (s *Store) ActiveBlockEntries(ctx context.Context) ([]BlockEntry, error) {
	all, err := s.ListBlockEntries(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := all[:0]
	for _, b := range all {
		if b.ExpiresAt == nil || b.ExpiresAt.After(now) {
			out = append(out, b)
		}
	}
	return out, nil
}

// BlockHit counts a turned away call.
func (s *Store) BlockHit(ctx context.Context, id int64) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `UPDATE blocklist SET hits = hits + 1, last_hit_at = ? WHERE id = ?`, now, id)
	return err
}

// AnonymousPolicy is what happens to inbound calls without a caller number.
type AnonymousPolicy struct {
	Action     string `json:"action" enum:"allow,reject,announce,target" doc:"allow = put through as usual"`
	TargetType string `json:"target_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external"`
	Target     string `json:"target,omitempty" required:"false"`
	ScheduleID *int64 `json:"schedule_id,omitempty" required:"false" doc:"Only while this schedule is closed (e.g. outside business hours); empty = always"`
}

// GetAnonymousPolicy reads the policy for anonymous callers.
func (s *Store) GetAnonymousPolicy(ctx context.Context) (AnonymousPolicy, error) {
	p := AnonymousPolicy{Action: "allow"}
	raw, err := s.GetSetting(ctx, "blocklist.anonymous", "")
	if err != nil || raw == "" {
		return p, err
	}
	err = jsonUnmarshal(raw, &p)
	if p.Action == "" {
		p.Action = "allow"
	}
	return p, err
}

// SetAnonymousPolicy stores the policy for anonymous callers.
func (s *Store) SetAnonymousPolicy(ctx context.Context, p AnonymousPolicy) error {
	return s.SetSetting(ctx, "blocklist.anonymous", jsonString(p))
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
