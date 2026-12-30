package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// Ring strategies of a group.
const (
	StrategySimultaneous = "simultaneous" // all at once
	StrategySequential   = "sequential"   // one after another
	StrategyLongestIdle  = "longest_idle" // longest idle first
	StrategyRoundRobin   = "round_robin"  // rotating
)

// Group is a group of extensions that can ring as a ring group.
type Group struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name" example:"Sales"`
	Number      string    `json:"number" example:"600" doc:"Internally dialable number, empty = none"`
	Strategy    string    `json:"strategy" enum:"simultaneous,sequential,longest_idle,round_robin"`
	RingSeconds int       `json:"ring_seconds" doc:"Ring time per member when not all ring at once"`
	Members     []string  `json:"members" doc:"Extension numbers in order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) groupMembers(ctx context.Context, id int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.number FROM group_members m JOIN extensions e ON e.id = m.extension_id
		WHERE m.group_id = ? ORDER BY m.position, m.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

const groupCols = `id, name, COALESCE(number, ''), strategy, ring_seconds, created_at, updated_at`

func scanGroup(row interface{ Scan(...any) error }) (Group, error) {
	var g Group
	err := row.Scan(&g.ID, &g.Name, &g.Number, &g.Strategy, &g.RingSeconds, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNotFound
	}
	return g, err
}

// ListGroups returns all groups with members.
func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+groupCols+` FROM groups ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, g)
	}
	rows.Close()
	for i := range out {
		if out[i].Members, err = s.groupMembers(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetGroup returns a group.
func (s *Store) GetGroup(ctx context.Context, id int64) (Group, error) {
	g, err := scanGroup(s.DB.QueryRowContext(ctx, `SELECT `+groupCols+` FROM groups WHERE id = ?`, id))
	if err != nil {
		return g, err
	}
	g.Members, err = s.groupMembers(ctx, id)
	return g, err
}

// GetGroupByNumber returns the group with this number.
func (s *Store) GetGroupByNumber(ctx context.Context, number string) (Group, error) {
	g, err := scanGroup(s.DB.QueryRowContext(ctx, `SELECT `+groupCols+` FROM groups WHERE number = ?`, number))
	if err != nil {
		return g, err
	}
	g.Members, err = s.groupMembers(ctx, g.ID)
	return g, err
}

// GroupsOf returns the IDs of an extension's groups.
func (s *Store) GroupsOf(ctx context.Context, number string) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.group_id FROM group_members m JOIN extensions e ON e.id = m.extension_id WHERE e.number = ?`, number)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SaveGroup creates a group (ID 0) or updates it. Members are numbers.
func (s *Store) SaveGroup(ctx context.Context, g *Group) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if g.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO groups(name, number, strategy, ring_seconds, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
				g.Name, nullStr(g.Number), g.Strategy, g.RingSeconds, now, now)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			g.ID, _ = res.LastInsertId()
			g.CreatedAt = now
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE groups SET name = ?, number = ?, strategy = ?, ring_seconds = ?, updated_at = ? WHERE id = ?`,
				g.Name, nullStr(g.Number), g.Strategy, g.RingSeconds, now, g.ID)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE group_id = ?`, g.ID); err != nil {
				return err
			}
		}
		g.UpdatedAt = now
		for i, num := range g.Members {
			var extID int64
			if err := tx.QueryRowContext(ctx, `SELECT id FROM extensions WHERE number = ?`, num).Scan(&extID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrReference
				}
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO group_members(group_id, extension_id, position, created_at, updated_at) VALUES(?, ?, ?, ?, ?)
				ON CONFLICT(group_id, extension_id) DO NOTHING`, g.ID, extID, i, now, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteGroup deletes a group.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "groups", id)
}

// --- ring chains ---

// ChainStep is a step of a ring chain.
type ChainStep struct {
	TargetType      string `json:"target_type" enum:"extension,group,external,queue,ivr,voicemail" doc:"Queue, IVR and voicemail end the chain (the call is answered there)"`
	Target          string `json:"target" example:"101" doc:"Extension number, group ID or external number with trunk prefix"`
	Seconds         int    `json:"seconds" required:"false" minimum:"5" maximum:"600" doc:"How long the step rings before moving on"`
	ContinueRinging bool   `json:"continue_ringing" required:"false" doc:"The previous steps keep ringing"`
}

// Chain is a ring chain.
type Chain struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name" example:"Reception"`
	Number    string      `json:"number" example:"700" doc:"Internally dialable number, empty = none"`
	Steps     []ChainStep `json:"steps"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

const chainCols = `id, name, COALESCE(number, ''), created_at, updated_at`

func (s *Store) chainSteps(ctx context.Context, id int64) ([]ChainStep, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT target_type, target, seconds, continue_ringing FROM chain_steps WHERE chain_id = ? ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChainStep{}
	for rows.Next() {
		var st ChainStep
		if err := rows.Scan(&st.TargetType, &st.Target, &st.Seconds, &st.ContinueRinging); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) getChain(ctx context.Context, where string, arg any) (Chain, error) {
	var c Chain
	err := s.DB.QueryRowContext(ctx, `SELECT `+chainCols+` FROM chains WHERE `+where, arg).Scan(&c.ID, &c.Name, &c.Number, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.Steps, err = s.chainSteps(ctx, c.ID)
	return c, err
}

// GetChain returns a chain.
func (s *Store) GetChain(ctx context.Context, id int64) (Chain, error) {
	return s.getChain(ctx, "id = ?", id)
}

// GetChainByNumber returns the chain with this number.
func (s *Store) GetChainByNumber(ctx context.Context, number string) (Chain, error) {
	return s.getChain(ctx, "number = ?", number)
}

// ListChains returns all chains.
func (s *Store) ListChains(ctx context.Context) ([]Chain, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+chainCols+` FROM chains ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []Chain{}
	for rows.Next() {
		var c Chain
		if err := rows.Scan(&c.ID, &c.Name, &c.Number, &c.CreatedAt, &c.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	rows.Close()
	for i := range out {
		if out[i].Steps, err = s.chainSteps(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SaveChain creates a chain (ID 0) or updates it.
func (s *Store) SaveChain(ctx context.Context, c *Chain) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if c.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO chains(name, number, created_at, updated_at) VALUES(?, ?, ?, ?)`, c.Name, nullStr(c.Number), now, now)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			c.ID, _ = res.LastInsertId()
			c.CreatedAt = now
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE chains SET name = ?, number = ?, updated_at = ? WHERE id = ?`, c.Name, nullStr(c.Number), now, c.ID)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM chain_steps WHERE chain_id = ?`, c.ID); err != nil {
				return err
			}
		}
		c.UpdatedAt = now
		for i, st := range c.Steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO chain_steps(chain_id, position, target_type, target, seconds, continue_ringing, created_at, updated_at)
				VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, i, st.TargetType, st.Target, st.Seconds, st.ContinueRinging, now, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteChain deletes a chain.
func (s *Store) DeleteChain(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "chains", id)
}

// NumberOwner says who owns a dialable number ("" = free).
// Returns e.g. "extension:3", "group:1" or "chain:2".
func (s *Store) NumberOwner(ctx context.Context, number string) (string, error) {
	for _, q := range []struct{ kind, table string }{{"extension", "extensions"}, {"group", "groups"}, {"chain", "chains"},
		{"queue", "queues"}, {"ivr", "ivrs"}, {"voicemail", "mailboxes"}, {"conference", "conference_rooms"}} {
		var id int64
		cond := ""
		if q.table == "mailboxes" {
			cond = " AND extension_id IS NULL" // extension mailboxes share the extension's number
		}
		err := s.DB.QueryRowContext(ctx, `SELECT id FROM `+q.table+` WHERE number = ?`+cond, number).Scan(&id)
		if err == nil {
			return q.kind + ":" + strconv.FormatInt(id, 10), nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	if p, err := s.GetParkSettings(ctx); err == nil && p.Owns(number) {
		return "park:0", nil
	}
	return "", nil
}
