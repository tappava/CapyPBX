// Package mcp lets AI agents use the PBX through the Model Context Protocol.
//
// It is meant for the local network only: requests from public addresses or
// through a proxy or tunnel are turned away. Agents get a fixed set of tools
// instead of the whole API, in three levels:
//
//   - read: always allowed
//   - change: harmless changes, carried out right away and undoable
//   - approve: prepared by the agent, carried out after a person approved
//     them in the web UI
//
// The tools use the PBX's own REST API inside the process, so validation,
// audit log and live events are the same as for everyone else. What they can
// reach there is limited by the list in routes.go.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"capypbx/internal/auth"
	"capypbx/internal/events"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// Path is where the PBX serves MCP.
const Path = "/mcp"

// ApprovalTime is how long a prepared change waits for approval.
const ApprovalTime = 15 * time.Minute

const settingKey = "mcp"

// Settings of the access for AI agents.
type Settings struct {
	Enabled        bool `json:"enabled" doc:"Serve MCP at /mcp in the local network"`
	MaskNumbers    bool `json:"mask_numbers" doc:"Hide the last digits of outside numbers from agents"`
	ChangesPerHour int  `json:"changes_per_hour" minimum:"1" maximum:"1000" doc:"Maximum number of changes per agent and hour"`
}

// Dialer turns a stored outside number into what a phone dials.
type Dialer interface {
	DialString(ctx context.Context, number string) string
}

// Service is the access for AI agents.
type Service struct {
	st      *store.Store
	auth    *auth.Service
	guard   *security.Guard
	bus     *events.Bus
	dial    Dialer
	log     *slog.Logger
	version string
	api     http.Handler
	handler http.Handler

	mu sync.Mutex // one change at a time: limit, decision and execution belong together
}

// New creates the service. SetAPI must follow before it serves requests.
func New(st *store.Store, a *auth.Service, g *security.Guard, bus *events.Bus, dial Dialer, log *slog.Logger, version string) *Service {
	s := &Service{st: st, auth: a, guard: g, bus: bus, dial: dial, log: log, version: version}
	s.handler = s.newHandler()
	return s
}

// SetAPI sets the handler that serves /api/v1.
func (s *Service) SetAPI(h http.Handler) { s.api = h }

// Settings returns the current settings; the access is off by default.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	out := Settings{ChangesPerHour: 20}
	v, err := s.st.GetSetting(ctx, settingKey, "")
	if err != nil {
		return Settings{}, err
	}
	if v != "" {
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			return Settings{}, err
		}
	}
	return out, nil
}

// SetSettings stores the settings; they apply right away.
func (s *Service) SetSettings(ctx context.Context, n Settings) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return s.st.SetSetting(ctx, settingKey, string(b))
}

// Errors of the decision about a change.
var (
	ErrNotPending = errors.New("not waiting for approval")
	ErrNoUndo     = errors.New("cannot be undone")
	errChanged    = errors.New("the setting was changed again in the meantime")
)

func (s *Service) publish(c store.AIChange) {
	// Everyone who may read gets events, so only say that something happened.
	s.bus.Publish(events.AgentChanged, map[string]any{"id": c.ID, "status": c.Status})
}

func agentPrincipal(a store.AIAgent, name string) *auth.Principal {
	return &auth.Principal{Kind: "agent", ID: a.ID, Name: name, Scopes: []string{auth.ScopeAdmin}}
}

// allowChange checks the limit. The caller holds s.mu.
func (s *Service) allowChange(ctx context.Context, a store.AIAgent) error {
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	n, err := s.st.CountAIChanges(ctx, a.ID, s.st.Now().Add(-time.Hour))
	if err != nil {
		return err
	}
	if n >= set.ChangesPerHour {
		return fmt.Errorf("limit reached: at most %d changes per hour, try again later", set.ChangesPerHour)
	}
	return nil
}

// apply carries out a change of the level "change" and stores it.
func (s *Service) apply(ctx context.Context, a store.AIAgent, remote string, act action) (store.AIChange, map[string]any, error) {
	ctx = context.WithoutCancel(ctx) // the change and its record belong together
	c := store.AIChange{AgentID: a.ID, AgentName: a.Name, Kind: act.Kind, Vars: map[string]any{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.allowChange(ctx, a); err != nil {
		return c, nil, err
	}
	res, err := s.execute(ctx, client{s: s, p: agentPrincipal(a, a.Name), remote: remote, level: levelChange}, act)
	if err != nil {
		return c, nil, err
	}
	c.Status, c.Vars, c.Undo = store.AIDone, res.Vars, res.undoJSON()
	c.Params, _ = json.Marshal(act)
	if err := s.st.CreateAIChange(ctx, &c); err != nil {
		// The change took effect; without the record it could not be traced.
		s.log.Error("record agent change", "agent", a.Name, "kind", act.Kind, "err", err)
		return c, nil, errors.New("the change was made but could not be recorded")
	}
	c.CanUndo = c.Undo != ""
	s.log.Info("agent change", "agent", a.Name, "kind", c.Kind, "change", c.ID)
	s.publish(c)
	return c, res.Reply, nil
}

// propose stores a change that waits for approval.
func (s *Service) propose(ctx context.Context, a store.AIAgent, remote string, act action) (store.AIChange, error) {
	ctx = context.WithoutCancel(ctx) // the change and its record belong together
	c := store.AIChange{AgentID: a.ID, AgentName: a.Name, Kind: act.Kind, Status: store.AIPending}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.allowChange(ctx, a); err != nil {
		return c, err
	}
	var err error
	if c.Vars, err = s.preview(ctx, client{s: s, p: agentPrincipal(a, a.Name), remote: remote, level: levelRead}, &act); err != nil {
		return c, err
	}
	if c.Params, err = json.Marshal(act); err != nil {
		return c, err
	}
	until := s.st.Now().Add(ApprovalTime)
	c.ExpiresAt = &until
	if err := s.st.CreateAIChange(ctx, &c); err != nil {
		return c, err
	}
	s.log.Info("agent asks for approval", "agent", a.Name, "kind", c.Kind, "change", c.ID)
	s.publish(c)
	return c, nil
}

// Approve carries out a prepared change. by is the person who approved it.
func (s *Service) Approve(ctx context.Context, id int64, by *auth.Principal, remote string) (store.AIChange, error) {
	ctx = context.WithoutCancel(ctx) // the change and its record belong together
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.st.GetAIChange(ctx, id)
	if err != nil {
		return c, err
	}
	if c.Status != store.AIPending {
		return c, ErrNotPending
	}
	var act action
	if err := json.Unmarshal(c.Params, &act); err != nil {
		return c, err
	}
	a := store.AIAgent{ID: c.AgentID}
	res, err := s.execute(ctx, client{s: s, p: agentPrincipal(a, c.AgentName+" (approved by "+by.Name+")"), remote: remote, level: levelApproved}, act)
	c.DecidedBy = by.Name
	if err != nil {
		c.Status, c.Error = store.AIFailed, err.Error()
	} else {
		c.Status, c.Undo = store.AIDone, res.undoJSON()
	}
	if err := s.st.DecideAIChange(ctx, c); err != nil {
		return c, err
	}
	s.log.Info("agent change approved", "agent", c.AgentName, "kind", c.Kind, "change", c.ID, "by", by.Name, "status", c.Status)
	s.publish(c)
	return s.st.GetAIChange(ctx, id)
}

// Reject turns a prepared change down.
func (s *Service) Reject(ctx context.Context, id int64, by *auth.Principal) (store.AIChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.st.GetAIChange(ctx, id)
	if err != nil {
		return c, err
	}
	if c.Status != store.AIPending {
		return c, ErrNotPending
	}
	c.Status, c.DecidedBy = store.AIRejected, by.Name
	if err := s.st.DecideAIChange(ctx, c); err != nil {
		return c, err
	}
	s.publish(c)
	return s.st.GetAIChange(ctx, id)
}

// Undo takes a change back, unless the setting was changed again since.
// by is a person or the agent itself.
func (s *Service) Undo(ctx context.Context, id int64, by *auth.Principal, remote string) (store.AIChange, error) {
	ctx = context.WithoutCancel(ctx) // the change and its record belong together
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.st.GetAIChange(ctx, id)
	if err != nil {
		return c, err
	}
	if !c.CanUndo {
		return c, ErrNoUndo
	}
	var u undo
	if err := json.Unmarshal([]byte(c.Undo), &u); err != nil {
		return c, err
	}
	if err := s.takeBack(ctx, client{s: s, p: by, remote: remote, level: levelApproved}, u); err != nil {
		return c, err
	}
	c.Status, c.DecidedBy = store.AIUndone, by.Actor()
	if by.Kind == "user" {
		c.DecidedBy = by.Name
	}
	if err := s.st.DecideAIChange(ctx, c); err != nil {
		return c, err
	}
	s.log.Info("agent change undone", "agent", c.AgentName, "kind", c.Kind, "change", c.ID, "by", c.DecidedBy)
	s.publish(c)
	return s.st.GetAIChange(ctx, id)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
