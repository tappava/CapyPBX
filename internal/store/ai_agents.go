package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// AIAgent is an AI program that may use the PBX through MCP. Reading is
// always allowed, everything else has its own switch.
type AIAgent struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name" example:"Claude Code on Anna's PC"`
	Prefix     string     `json:"prefix" doc:"Identifying part of the key (tfm_<prefix>_...)"`
	KeyHash    string     `json:"-"`
	CanChange  bool       `json:"can_change" doc:"May make harmless changes right away (do not disturb, forwarding, block list, conference rooms)"`
	CanPropose bool       `json:"can_propose" doc:"May prepare further changes that a person approves in the web UI"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Status of a change by an agent.
const (
	AIPending  = "pending"
	AIDone     = "done"
	AIRejected = "rejected"
	AIExpired  = "expired"
	AIFailed   = "failed"
	AIUndone   = "undone"
)

// AIChange is something an agent changed or wants to change.
type AIChange struct {
	ID        int64           `json:"id"`
	AgentID   int64           `json:"agent_id"`
	AgentName string          `json:"agent_name"`
	Kind      string          `json:"kind" enum:"dnd,hide_number,forward,block,unblock,conference_create,conference_delete,extension_create,extension_rename,extension_delete,template,keys"`
	Status    string          `json:"status" enum:"pending,done,rejected,expired,failed,undone"`
	Vars      map[string]any  `json:"vars" doc:"What it is about: number, name, old and new value"`
	Params    json.RawMessage `json:"-"`
	Undo      string          `json:"-"`
	CanUndo   bool            `json:"can_undo"`
	Error     string          `json:"error,omitempty"`
	DecidedBy string          `json:"decided_by,omitempty" doc:"Who approved, rejected or undid it"`
	ExpiresAt *time.Time      `json:"expires_at,omitempty" doc:"A pending change can be approved until then"`
	DecidedAt *time.Time      `json:"decided_at,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

const aiAgentCols = `id, name, prefix, key_hash, can_change, can_propose, last_used_at, revoked_at, created_at`

func scanAIAgent(row interface{ Scan(...any) error }) (AIAgent, error) {
	var a AIAgent
	var last, revoked sql.NullTime
	err := row.Scan(&a.ID, &a.Name, &a.Prefix, &a.KeyHash, &a.CanChange, &a.CanPropose, &last, &revoked, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	a.LastUsedAt, a.RevokedAt = timePtr(last), timePtr(revoked)
	return a, err
}

// CreateAIAgent stores an agent.
func (s *Store) CreateAIAgent(ctx context.Context, a *AIAgent, createdBy int64) error {
	now := s.now()
	var by any
	if createdBy > 0 {
		by = createdBy
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_agents(name, prefix, key_hash, can_change, can_propose, created_by, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, a.Name, a.Prefix, a.KeyHash, a.CanChange, a.CanPropose, by, now, now)
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	a.CreatedAt = now
	return nil
}

// GetAIAgent returns an agent.
func (s *Store) GetAIAgent(ctx context.Context, id int64) (AIAgent, error) {
	return scanAIAgent(s.DB.QueryRowContext(ctx, `SELECT `+aiAgentCols+` FROM ai_agents WHERE id = ?`, id))
}

// GetAIAgentByPrefix finds an agent whose key is not revoked.
func (s *Store) GetAIAgentByPrefix(ctx context.Context, prefix string) (AIAgent, error) {
	return scanAIAgent(s.DB.QueryRowContext(ctx, `SELECT `+aiAgentCols+` FROM ai_agents WHERE prefix = ? AND revoked_at IS NULL`, prefix))
}

// ListAIAgents returns all agents.
func (s *Store) ListAIAgents(ctx context.Context) ([]AIAgent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+aiAgentCols+` FROM ai_agents ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIAgent{}
	for rows.Next() {
		a, err := scanAIAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateAIAgent changes the name and permissions of an agent that is not revoked.
func (s *Store) UpdateAIAgent(ctx context.Context, a AIAgent) error {
	return s.oneRow(ctx, `UPDATE ai_agents SET name = ?, can_change = ?, can_propose = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`,
		a.Name, a.CanChange, a.CanPropose, s.now(), a.ID)
}

// RevokeAIAgent revokes the key of an agent and rejects its open requests.
func (s *Store) RevokeAIAgent(ctx context.Context, id int64, by string) error {
	now := s.now()
	if err := s.oneRow(ctx, `UPDATE ai_agents SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, now, now, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE ai_changes SET status = ?, decided_by = ?, decided_at = ?, updated_at = ? WHERE agent_id = ? AND status = ?`,
		AIRejected, by, now, now, id, AIPending)
	return err
}

// TouchAIAgent records the last use.
func (s *Store) TouchAIAgent(ctx context.Context, id int64) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `UPDATE ai_agents SET last_used_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
	return err
}

func (s *Store) oneRow(ctx context.Context, q string, args ...any) error {
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const aiChangeCols = `c.id, c.agent_id, a.name, c.kind, c.status, c.vars, c.params, c.undo, c.error, c.decided_by, c.expires_at, c.decided_at, c.created_at`

func scanAIChange(row interface{ Scan(...any) error }) (AIChange, error) {
	var c AIChange
	var vars, params string
	var exp, dec sql.NullTime
	err := row.Scan(&c.ID, &c.AgentID, &c.AgentName, &c.Kind, &c.Status, &vars, &params, &c.Undo, &c.Error, &c.DecidedBy, &exp, &dec, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.Vars = map[string]any{}
	_ = json.Unmarshal([]byte(vars), &c.Vars)
	c.Params = json.RawMessage(params)
	c.CanUndo = c.Undo != "" && c.Status == AIDone
	c.ExpiresAt, c.DecidedAt = timePtr(exp), timePtr(dec)
	return c, nil
}

// CreateAIChange stores a change.
func (s *Store) CreateAIChange(ctx context.Context, c *AIChange) error {
	vars, err := json.Marshal(c.Vars)
	if err != nil {
		return err
	}
	if len(c.Params) == 0 {
		c.Params = json.RawMessage("{}")
	}
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_changes(agent_id, kind, status, vars, params, undo, error, expires_at, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.AgentID, c.Kind, c.Status, string(vars), string(c.Params), c.Undo, c.Error, nullTime(c.ExpiresAt), now, now)
	if err != nil {
		return err
	}
	c.ID, _ = res.LastInsertId()
	c.CreatedAt = now
	return nil
}

// DecideAIChange stores the outcome of a change.
func (s *Store) DecideAIChange(ctx context.Context, c AIChange) error {
	vars, err := json.Marshal(c.Vars)
	if err != nil {
		return err
	}
	now := s.now()
	return s.oneRow(ctx, `UPDATE ai_changes SET status = ?, vars = ?, undo = ?, error = ?, decided_by = ?, decided_at = ?, updated_at = ? WHERE id = ?`,
		c.Status, string(vars), c.Undo, c.Error, c.DecidedBy, now, now, c.ID)
}

// expireAIChanges ends requests that nobody approved in time.
func (s *Store) expireAIChanges(ctx context.Context) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `UPDATE ai_changes SET status = ?, updated_at = ? WHERE status = ? AND expires_at <= ?`, AIExpired, now, AIPending, now)
	return err
}

// GetAIChange returns a change.
func (s *Store) GetAIChange(ctx context.Context, id int64) (AIChange, error) {
	if err := s.expireAIChanges(ctx); err != nil {
		return AIChange{}, err
	}
	return scanAIChange(s.DB.QueryRowContext(ctx, `SELECT `+aiChangeCols+` FROM ai_changes c JOIN ai_agents a ON a.id = c.agent_id WHERE c.id = ?`, id))
}

// ListAIChanges returns the latest changes. agentID 0 = all agents, status "" = all.
func (s *Store) ListAIChanges(ctx context.Context, agentID int64, status string, limit int) ([]AIChange, error) {
	if err := s.expireAIChanges(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+aiChangeCols+` FROM ai_changes c JOIN ai_agents a ON a.id = c.agent_id
		WHERE (? = 0 OR c.agent_id = ?) AND (? = '' OR c.status = ?) ORDER BY c.id DESC LIMIT ?`, agentID, agentID, status, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIChange{}
	for rows.Next() {
		c, err := scanAIChange(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountAIChanges counts the changes of an agent since a point in time.
func (s *Store) CountAIChanges(ctx context.Context, agentID int64, since time.Time) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_changes WHERE agent_id = ? AND created_at > ?`, agentID, since.UTC()).Scan(&n)
	return n, err
}
