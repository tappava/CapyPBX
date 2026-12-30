package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Agent is an extension in a queue.
type Agent struct {
	Number   string `json:"number" example:"101"`
	LoggedIn bool   `json:"logged_in" doc:"Logged in (receives calls)"`
	Paused   bool   `json:"paused" doc:"Paused (logged in but receives no calls)"`
}

// Queue is a call queue.
type Queue struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name" example:"Support"`
	Number              string    `json:"number" example:"650"`
	Strategy            string    `json:"strategy" enum:"simultaneous,sequential,longest_idle,round_robin"`
	RingSeconds         int       `json:"ring_seconds" doc:"Ring time per agent (except when all ring at once)"`
	MaxWaitSeconds      int       `json:"max_wait_seconds" doc:"The overflow applies after this waiting time"`
	OverflowType        string    `json:"overflow_type" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"Target after the maximum waiting time; empty = hang up"`
	OverflowTarget      string    `json:"overflow_target"`
	OverflowNoAgents    bool      `json:"overflow_no_agents" doc:"Go to the overflow immediately when no agent is logged in"`
	PlaylistID          *int64    `json:"playlist_id,omitempty" doc:"Hold music (empty = built-in music)"`
	WelcomePromptID     *int64    `json:"welcome_prompt_id,omitempty" doc:"Greeting (empty = default prompt)"`
	AnnouncePosition    bool      `json:"announce_position"`
	AnnounceSeconds     int       `json:"announce_seconds" doc:"Announce the position every n seconds"`
	ServiceLevelSeconds int       `json:"service_level_seconds" doc:"Service level: share of calls answered within this time"`
	WrapupSeconds       int       `json:"wrapup_seconds" doc:"An agent's wrap-up time after a call"`
	Agents              []Agent   `json:"agents"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

const queueCols = `id, name, COALESCE(number, ''), strategy, ring_seconds, max_wait_seconds, overflow_type, overflow_target, overflow_no_agents,
	playlist_id, welcome_prompt_id, announce_position, announce_seconds, service_level_seconds, wrapup_seconds, created_at, updated_at`

func scanQueue(row interface{ Scan(...any) error }) (Queue, error) {
	var q Queue
	var pl, wp sql.NullInt64
	err := row.Scan(&q.ID, &q.Name, &q.Number, &q.Strategy, &q.RingSeconds, &q.MaxWaitSeconds, &q.OverflowType, &q.OverflowTarget, &q.OverflowNoAgents,
		&pl, &wp, &q.AnnouncePosition, &q.AnnounceSeconds, &q.ServiceLevelSeconds, &q.WrapupSeconds, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return q, ErrNotFound
	}
	if pl.Valid {
		q.PlaylistID = &pl.Int64
	}
	if wp.Valid {
		q.WelcomePromptID = &wp.Int64
	}
	return q, err
}

func (s *Store) queueAgents(ctx context.Context, id int64) ([]Agent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.number, a.logged_in, a.paused FROM queue_agents a JOIN extensions e ON e.id = a.extension_id
		WHERE a.queue_id = ? ORDER BY a.position, a.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		var a Agent
		if err := rows.Scan(&a.Number, &a.LoggedIn, &a.Paused); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListQueues returns all queues with agents.
func (s *Store) ListQueues(ctx context.Context) ([]Queue, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+queueCols+` FROM queues ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []Queue{}
	for rows.Next() {
		q, err := scanQueue(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, q)
	}
	rows.Close()
	for i := range out {
		if out[i].Agents, err = s.queueAgents(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetQueue returns a queue.
func (s *Store) GetQueue(ctx context.Context, id int64) (Queue, error) {
	q, err := scanQueue(s.DB.QueryRowContext(ctx, `SELECT `+queueCols+` FROM queues WHERE id = ?`, id))
	if err != nil {
		return q, err
	}
	q.Agents, err = s.queueAgents(ctx, id)
	return q, err
}

// GetQueueByNumber finds a queue by number.
func (s *Store) GetQueueByNumber(ctx context.Context, number string) (Queue, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM queues WHERE number = ?`, number).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Queue{}, ErrNotFound
	}
	if err != nil {
		return Queue{}, err
	}
	return s.GetQueue(ctx, id)
}

// SaveQueue creates or updates; the agent list is replaced (state is kept
// for existing agents, new ones are logged in).
func (s *Store) SaveQueue(ctx context.Context, q *Queue) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		args := []any{q.Name, nullStr(q.Number), q.Strategy, q.RingSeconds, q.MaxWaitSeconds, q.OverflowType, q.OverflowTarget, q.OverflowNoAgents,
			nullID(q.PlaylistID), nullID(q.WelcomePromptID), q.AnnouncePosition, q.AnnounceSeconds, q.ServiceLevelSeconds, q.WrapupSeconds}
		if q.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO queues(name, number, strategy, ring_seconds, max_wait_seconds, overflow_type, overflow_target,
				overflow_no_agents, playlist_id, welcome_prompt_id, announce_position, announce_seconds, service_level_seconds, wrapup_seconds,
				created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, now, now)...)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			q.ID, _ = res.LastInsertId()
			q.CreatedAt = now
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE queues SET name = ?, number = ?, strategy = ?, ring_seconds = ?, max_wait_seconds = ?,
				overflow_type = ?, overflow_target = ?, overflow_no_agents = ?, playlist_id = ?, welcome_prompt_id = ?, announce_position = ?,
				announce_seconds = ?, service_level_seconds = ?, wrapup_seconds = ?, updated_at = ? WHERE id = ?`, append(args, now, q.ID)...)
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
		q.UpdatedAt = now
		keep := map[int64]bool{}
		for i, a := range q.Agents {
			var extID int64
			if err := tx.QueryRowContext(ctx, `SELECT id FROM extensions WHERE number = ?`, a.Number).Scan(&extID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrReference
				}
				return err
			}
			keep[extID] = true
			if _, err := tx.ExecContext(ctx, `INSERT INTO queue_agents(queue_id, extension_id, position, logged_in, paused, created_at, updated_at)
				VALUES(?, ?, ?, 1, 0, ?, ?) ON CONFLICT(queue_id, extension_id) DO UPDATE SET position = excluded.position`, q.ID, extID, i, now, now); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT extension_id FROM queue_agents WHERE queue_id = ?`, q.ID)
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
			if _, err := tx.ExecContext(ctx, `DELETE FROM queue_agents WHERE queue_id = ? AND extension_id = ?`, q.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteQueue deletes a queue.
func (s *Store) DeleteQueue(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "queues", id)
}

// SetAgentState logs an agent in/out or sets the pause.
// queueID 0 = in all of the extension's queues. Returns the number
// of queues affected.
func (s *Store) SetAgentState(ctx context.Context, queueID int64, number string, loggedIn, paused *bool) (int, error) {
	q := `UPDATE queue_agents SET updated_at = ?`
	args := []any{s.now()}
	if loggedIn != nil {
		q += `, logged_in = ?`
		args = append(args, *loggedIn)
	}
	if paused != nil {
		q += `, paused = ?`
		args = append(args, *paused)
	}
	q += ` WHERE extension_id = (SELECT id FROM extensions WHERE number = ?)`
	args = append(args, number)
	if queueID != 0 {
		q += ` AND queue_id = ?`
		args = append(args, queueID)
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// AgentPaused reports whether an extension is paused in any queue.
func (s *Store) AgentPaused(ctx context.Context, number string) bool {
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_agents a JOIN extensions e ON e.id = a.extension_id WHERE e.number = ? AND a.paused = 1`, number).Scan(&n)
	return n > 0
}

// QueueCall is an entry of the queue statistics.
type QueueCall struct {
	QueueID      int64
	CallerNumber string
	Agent        string
	Result       string // answered, overflow, abandoned
	WaitS        int
	EnteredAt    time.Time
}

// AddQueueCall writes a caller's statistics.
func (s *Store) AddQueueCall(ctx context.Context, c QueueCall) error {
	now := s.now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO queue_calls(queue_id, caller_number, agent, result, wait_s, entered_at, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, c.QueueID, c.CallerNumber, c.Agent, c.Result, c.WaitS, c.EnteredAt, now, now)
	return err
}

// QueueStats is the evaluation of a queue.
type QueueStats struct {
	Calls        int     `json:"calls"`
	Answered     int     `json:"answered"`
	Overflow     int     `json:"overflow"`
	Abandoned    int     `json:"abandoned"`
	AvgWaitS     int     `json:"avg_wait_s"`
	ServiceLevel float64 `json:"service_level" doc:"Share (0–1) of calls answered within the service level time"`
}

// GetQueueStats evaluates the calls since since.
func (s *Store) GetQueueStats(ctx context.Context, queueID int64, slSeconds int, since time.Time) (QueueStats, error) {
	var st QueueStats
	var wait sql.NullFloat64
	var inSL int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(result = 'answered'), 0), COALESCE(SUM(result = 'overflow'), 0), COALESCE(SUM(result = 'abandoned'), 0),
		AVG(wait_s), COALESCE(SUM(result = 'answered' AND wait_s <= ?), 0)
		FROM queue_calls WHERE queue_id = ? AND entered_at >= ?`, slSeconds, queueID, since).
		Scan(&st.Calls, &st.Answered, &st.Overflow, &st.Abandoned, &wait, &inSL)
	if err != nil {
		return st, err
	}
	st.AvgWaitS = int(wait.Float64 + 0.5)
	if st.Calls > 0 {
		st.ServiceLevel = float64(inSL) / float64(st.Calls)
	}
	return st, nil
}

// --- IVR menus ---

// IVROption is a key in the IVR menu.
type IVROption struct {
	Digit      string `json:"digit" pattern:"^[0-9*#]$"`
	ActionType string `json:"action_type" enum:"extension,group,chain,queue,ivr,voicemail,external,language,repeat,back,hangup"`
	Target     string `json:"target" required:"false" doc:"Number, ID or language (de/en) depending on the action"`
}

// IVR is an IVR menu.
type IVR struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name" example:"Main menu"`
	Number          string      `json:"number"`
	PromptID        *int64      `json:"prompt_id,omitempty" doc:"Menu prompt"`
	Language        string      `json:"language" enum:",de,en" doc:"Language for this menu; empty = the caller's language"`
	TimeoutSeconds  int         `json:"timeout_seconds" doc:"Time to wait for input after the prompt"`
	Retries         int         `json:"retries" doc:"Repetitions on wrong or missing input"`
	DirectDial      bool        `json:"direct_dial" doc:"Callers may dial an internal number directly"`
	InvalidPromptID *int64      `json:"invalid_prompt_id,omitempty" doc:"Prompt on wrong input (empty = default)"`
	TimeoutType     string      `json:"timeout_type" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"Target when nothing was chosen after all repetitions; empty = hang up"`
	TimeoutTarget   string      `json:"timeout_target"`
	Options         []IVROption `json:"options"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

const ivrCols = `id, name, COALESCE(number, ''), prompt_id, language, timeout_seconds, retries, direct_dial, invalid_prompt_id,
	timeout_type, timeout_target, created_at, updated_at`

func scanIVR(row interface{ Scan(...any) error }) (IVR, error) {
	var v IVR
	var p, ip sql.NullInt64
	err := row.Scan(&v.ID, &v.Name, &v.Number, &p, &v.Language, &v.TimeoutSeconds, &v.Retries, &v.DirectDial, &ip,
		&v.TimeoutType, &v.TimeoutTarget, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotFound
	}
	if p.Valid {
		v.PromptID = &p.Int64
	}
	if ip.Valid {
		v.InvalidPromptID = &ip.Int64
	}
	return v, err
}

func (s *Store) ivrOptions(ctx context.Context, id int64) ([]IVROption, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT digit, action_type, target FROM ivr_options WHERE ivr_id = ?
		ORDER BY CASE digit WHEN '*' THEN 10 WHEN '#' THEN 11 WHEN '0' THEN 9.5 ELSE CAST(digit AS INTEGER) END`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IVROption{}
	for rows.Next() {
		var o IVROption
		if err := rows.Scan(&o.Digit, &o.ActionType, &o.Target); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListIVRs returns all IVR menus.
func (s *Store) ListIVRs(ctx context.Context) ([]IVR, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+ivrCols+` FROM ivrs ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out := []IVR{}
	for rows.Next() {
		v, err := scanIVR(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, v)
	}
	rows.Close()
	for i := range out {
		if out[i].Options, err = s.ivrOptions(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetIVR returns an IVR menu.
func (s *Store) GetIVR(ctx context.Context, id int64) (IVR, error) {
	v, err := scanIVR(s.DB.QueryRowContext(ctx, `SELECT `+ivrCols+` FROM ivrs WHERE id = ?`, id))
	if err != nil {
		return v, err
	}
	v.Options, err = s.ivrOptions(ctx, id)
	return v, err
}

// GetIVRByNumber finds an IVR menu by number.
func (s *Store) GetIVRByNumber(ctx context.Context, number string) (IVR, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM ivrs WHERE number = ?`, number).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return IVR{}, ErrNotFound
	}
	if err != nil {
		return IVR{}, err
	}
	return s.GetIVR(ctx, id)
}

// SaveIVR creates or updates (keys are replaced).
func (s *Store) SaveIVR(ctx context.Context, v *IVR) error {
	now := s.now()
	return s.Tx(ctx, func(tx *sql.Tx) error {
		args := []any{v.Name, nullStr(v.Number), nullID(v.PromptID), v.Language, v.TimeoutSeconds, v.Retries, v.DirectDial,
			nullID(v.InvalidPromptID), v.TimeoutType, v.TimeoutTarget}
		if v.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO ivrs(name, number, prompt_id, language, timeout_seconds, retries, direct_dial,
				invalid_prompt_id, timeout_type, timeout_target, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, now, now)...)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			v.ID, _ = res.LastInsertId()
			v.CreatedAt = now
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE ivrs SET name = ?, number = ?, prompt_id = ?, language = ?, timeout_seconds = ?, retries = ?,
				direct_dial = ?, invalid_prompt_id = ?, timeout_type = ?, timeout_target = ?, updated_at = ? WHERE id = ?`, append(args, now, v.ID)...)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM ivr_options WHERE ivr_id = ?`, v.ID); err != nil {
				return err
			}
		}
		v.UpdatedAt = now
		for _, o := range v.Options {
			_, err := tx.ExecContext(ctx, `INSERT INTO ivr_options(ivr_id, digit, action_type, target, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
				v.ID, o.Digit, o.ActionType, o.Target, now, now)
			if isUnique(err) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteIVR deletes an IVR menu.
func (s *Store) DeleteIVR(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "ivrs", id)
}
