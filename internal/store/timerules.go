package store

import (
	"context"
	"database/sql"
	"errors"
)

// Owners of time rules.
const (
	RuleOwnerRoute = "route"
	RuleOwnerGroup = "group"
	RuleOwnerChain = "chain"
)

// TimeRule sends calls for an inbound route, group or chain to another
// target while a schedule is closed (or open).
type TimeRule struct {
	ID         int64
	OwnerType  string
	OwnerID    int64
	Position   int
	ScheduleID int64
	ActiveWhen string // closed or open
	TargetType string
	Target     string
	Note       string
	Enabled    bool
}

const timeRuleCols = `id, owner_type, owner_id, position, schedule_id, active_when, target_type, target, note, enabled`

func scanTimeRule(sc interface{ Scan(...any) error }) (TimeRule, error) {
	var r TimeRule
	err := sc.Scan(&r.ID, &r.OwnerType, &r.OwnerID, &r.Position, &r.ScheduleID, &r.ActiveWhen, &r.TargetType, &r.Target, &r.Note, &r.Enabled)
	return r, err
}

func (s *Store) queryTimeRules(ctx context.Context, q string, args ...any) ([]TimeRule, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimeRule{}
	for rows.Next() {
		r, err := scanTimeRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListTimeRules returns all rules, by owner and position.
func (s *Store) ListTimeRules(ctx context.Context) ([]TimeRule, error) {
	return s.queryTimeRules(ctx, `SELECT `+timeRuleCols+` FROM time_rules ORDER BY owner_type, owner_id, position, id`)
}

// TimeRulesFor returns the enabled rules of one owner in evaluation order.
func (s *Store) TimeRulesFor(ctx context.Context, ownerType string, ownerID int64) ([]TimeRule, error) {
	return s.queryTimeRules(ctx, `SELECT `+timeRuleCols+` FROM time_rules WHERE owner_type = ? AND owner_id = ? AND enabled = 1 ORDER BY position, id`, ownerType, ownerID)
}

// GetTimeRule returns one rule.
func (s *Store) GetTimeRule(ctx context.Context, id int64) (TimeRule, error) {
	r, err := scanTimeRule(s.DB.QueryRowContext(ctx, `SELECT `+timeRuleCols+` FROM time_rules WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// SaveTimeRule creates or updates a rule.
func (s *Store) SaveTimeRule(ctx context.Context, r *TimeRule) error {
	now := s.now()
	if r.ID == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO time_rules(owner_type, owner_id, position, schedule_id, active_when, target_type, target, note, enabled, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.OwnerType, r.OwnerID, r.Position, r.ScheduleID, r.ActiveWhen, r.TargetType, r.Target, r.Note, r.Enabled, now, now)
		if err != nil {
			return fkErr(err)
		}
		r.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE time_rules SET owner_type = ?, owner_id = ?, position = ?, schedule_id = ?, active_when = ?, target_type = ?, target = ?, note = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		r.OwnerType, r.OwnerID, r.Position, r.ScheduleID, r.ActiveWhen, r.TargetType, r.Target, r.Note, r.Enabled, now, r.ID)
	if err != nil {
		return fkErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteTimeRule deletes a rule.
func (s *Store) DeleteTimeRule(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "time_rules", id)
}

// DeleteTimeRulesOf removes the rules of a deleted owner.
func (s *Store) DeleteTimeRulesOf(ctx context.Context, ownerType string, ownerID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM time_rules WHERE owner_type = ? AND owner_id = ?`, ownerType, ownerID)
	return err
}
