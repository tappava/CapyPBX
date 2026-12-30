package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	sipcore "capypbx/internal/sip"
	"capypbx/internal/store"
)

// QueueFields describes a queue.
type QueueFields struct {
	Name                string   `json:"name" minLength:"1" maxLength:"100" example:"Support"`
	Number              string   `json:"number,omitempty" required:"false" example:"650"`
	Strategy            string   `json:"strategy,omitempty" required:"false" enum:"simultaneous,sequential,longest_idle,round_robin" default:"longest_idle"`
	RingSeconds         int      `json:"ring_seconds,omitempty" required:"false" minimum:"5" maximum:"300" default:"20"`
	MaxWaitSeconds      int      `json:"max_wait_seconds,omitempty" required:"false" minimum:"5" maximum:"7200" default:"300"`
	OverflowType        string   `json:"overflow_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external"`
	OverflowTarget      string   `json:"overflow_target,omitempty" required:"false"`
	OverflowNoAgents    bool     `json:"overflow_no_agents" required:"false"`
	PlaylistID          *int64   `json:"playlist_id,omitempty" required:"false"`
	WelcomePromptID     *int64   `json:"welcome_prompt_id,omitempty" required:"false"`
	AnnouncePosition    bool     `json:"announce_position" required:"false"`
	AnnounceSeconds     int      `json:"announce_seconds,omitempty" required:"false" minimum:"10" maximum:"600" default:"30"`
	ServiceLevelSeconds int      `json:"service_level_seconds,omitempty" required:"false" minimum:"5" maximum:"600" default:"20"`
	WrapupSeconds       int      `json:"wrapup_seconds" required:"false" minimum:"0" maximum:"600"`
	Agents              []string `json:"agents" doc:"Extension numbers (order matters for round robin)"`
}

type QueueListOut struct{ Body []store.Queue }
type QueueOut struct{ Body store.Queue }
type QueueCreateIn struct{ Body QueueFields }
type QueueUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body QueueFields
}
type QueueLiveOut struct{ Body sipcore.QueueLive }
type QueueStatsIn struct {
	ID    int64 `path:"id" minimum:"1"`
	Hours int   `query:"hours" minimum:"1" maximum:"8760" default:"24" doc:"Period in hours"`
}
type QueueStatsOut struct {
	Body struct {
		store.QueueStats
		Hours               int `json:"hours"`
		ServiceLevelSeconds int `json:"service_level_seconds"`
	}
}
type AgentStateIn struct {
	ID     int64  `path:"id" minimum:"1"`
	Number string `path:"number"`
	Body   struct {
		LoggedIn *bool `json:"logged_in,omitempty" required:"false"`
		Paused   *bool `json:"paused,omitempty" required:"false"`
	}
}

// IVRFields describes an IVR menu.
type IVRFields struct {
	Name            string            `json:"name" minLength:"1" maxLength:"100" example:"Main menu"`
	Number          string            `json:"number,omitempty" required:"false" example:"500"`
	PromptID        *int64            `json:"prompt_id,omitempty" required:"false"`
	Language        string            `json:"language,omitempty" required:"false" enum:",de,en"`
	TimeoutSeconds  int               `json:"timeout_seconds,omitempty" required:"false" minimum:"1" maximum:"60" default:"5"`
	Retries         int               `json:"retries" required:"false" minimum:"0" maximum:"10"`
	DirectDial      bool              `json:"direct_dial" required:"false"`
	InvalidPromptID *int64            `json:"invalid_prompt_id,omitempty" required:"false"`
	TimeoutType     string            `json:"timeout_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external"`
	TimeoutTarget   string            `json:"timeout_target,omitempty" required:"false"`
	Options         []store.IVROption `json:"options" maxItems:"12"`
}

type IVRListOut struct{ Body []store.IVR }
type IVROut struct{ Body store.IVR }
type IVRCreateIn struct{ Body IVRFields }
type IVRUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body IVRFields
}
type IVRSimIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		Language string   `json:"language,omitempty" required:"false" enum:"de,en" default:"de"`
		Inputs   []string `json:"inputs" maxItems:"30" example:"[\"9\",\"2\"]" doc:"Inputs in order: key or digit sequence, \"\" = press nothing"`
	}
}
type IVRSimOut struct {
	Body struct {
		Steps  []sipcore.SimStep `json:"steps"`
		Result *sipcore.SimStep  `json:"result" doc:"Where the caller ends up (goto) or hangup"`
	}
}

func (a *API) promptRef(ctx context.Context, id *int64) error {
	if id != nil && *id != 0 {
		if _, err := a.Store.GetPrompt(ctx, *id); err != nil {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
		}
	}
	return nil
}

func (a *API) queueFrom(ctx context.Context, id int64, f QueueFields) (store.Queue, error) {
	q := store.Queue{ID: id, Name: strings.TrimSpace(f.Name), Number: strings.TrimSpace(f.Number), Strategy: f.Strategy, RingSeconds: f.RingSeconds,
		MaxWaitSeconds: f.MaxWaitSeconds, OverflowType: f.OverflowType, OverflowTarget: strings.TrimSpace(f.OverflowTarget), OverflowNoAgents: f.OverflowNoAgents,
		PlaylistID: f.PlaylistID, WelcomePromptID: f.WelcomePromptID, AnnouncePosition: f.AnnouncePosition, AnnounceSeconds: f.AnnounceSeconds,
		ServiceLevelSeconds: f.ServiceLevelSeconds, WrapupSeconds: f.WrapupSeconds, Agents: []store.Agent{}}
	if q.Strategy == "" {
		q.Strategy = store.StrategyLongestIdle
	}
	for p, d := range map[*int]int{&q.RingSeconds: 20, &q.MaxWaitSeconds: 300, &q.AnnounceSeconds: 30, &q.ServiceLevelSeconds: 20} {
		if *p == 0 {
			*p = d
		}
	}
	if q.OverflowType == "" || q.OverflowTarget == "" {
		q.OverflowType, q.OverflowTarget = "", ""
	} else if err := a.checkTarget(ctx, q.OverflowType, q.OverflowTarget); err != nil {
		return q, err
	}
	if q.PlaylistID != nil && *q.PlaylistID != 0 {
		if _, err := a.Store.GetPlaylist(ctx, *q.PlaylistID); err != nil {
			return q, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
		}
	}
	if err := a.promptRef(ctx, q.WelcomePromptID); err != nil {
		return q, err
	}
	seen := map[string]bool{}
	for _, n := range f.Agents {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		if _, err := a.Store.GetExtensionByNumber(ctx, n); err != nil {
			return q, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", n)
		}
		seen[n] = true
		q.Agents = append(q.Agents, store.Agent{Number: n})
	}
	return q, a.checkNumber(ctx, q.Number, "queue:"+strconv.FormatInt(id, 10))
}

func (a *API) ivrFrom(ctx context.Context, id int64, f IVRFields) (store.IVR, error) {
	v := store.IVR{ID: id, Name: strings.TrimSpace(f.Name), Number: strings.TrimSpace(f.Number), PromptID: f.PromptID, Language: f.Language,
		TimeoutSeconds: f.TimeoutSeconds, Retries: f.Retries, DirectDial: f.DirectDial, InvalidPromptID: f.InvalidPromptID,
		TimeoutType: f.TimeoutType, TimeoutTarget: strings.TrimSpace(f.TimeoutTarget), Options: []store.IVROption{}}
	if v.TimeoutSeconds == 0 {
		v.TimeoutSeconds = 5
	}
	for _, p := range []*int64{v.PromptID, v.InvalidPromptID} {
		if err := a.promptRef(ctx, p); err != nil {
			return v, err
		}
	}
	if v.TimeoutType == "" || v.TimeoutTarget == "" {
		v.TimeoutType, v.TimeoutTarget = "", ""
	} else if err := a.checkTarget(ctx, v.TimeoutType, v.TimeoutTarget); err != nil {
		return v, err
	}
	seen := map[string]bool{}
	for _, o := range f.Options {
		o.Target = strings.TrimSpace(o.Target)
		if seen[o.Digit] {
			return v, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.duplicate_digit", "digit", o.Digit)
		}
		seen[o.Digit] = true
		switch o.ActionType {
		case "repeat", "back", "hangup":
			o.Target = ""
		case "language":
			if o.Target != "de" && o.Target != "en" {
				return v, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_language")
			}
		default:
			if err := a.checkTarget(ctx, o.ActionType, o.Target); err != nil {
				return v, err
			}
		}
		v.Options = append(v.Options, o)
	}
	return v, a.checkNumber(ctx, v.Number, "ivr:"+strconv.FormatInt(id, 10))
}

func (a *API) registerQueues() {
	const tag = "Queues"
	huma.Register(a.huma, op(http.MethodGet, "/queues", "list-queues", "Queues with agents", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*QueueListOut, error) {
			list, err := a.Store.ListQueues(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &QueueListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/queues/{id}", "get-queue", "Get a queue", tag, "read"),
		func(ctx context.Context, in *IDPath) (*QueueOut, error) {
			q, err := a.Store.GetQueue(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.queue_not_found")
			}
			return &QueueOut{Body: q}, nil
		})
	qc := op(http.MethodPost, "/queues", "create-queue", "Create queue", tag, "admin")
	qc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, qc, func(ctx context.Context, in *QueueCreateIn) (*QueueOut, error) {
		q, err := a.queueFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveQueue(ctx, &q); err != nil {
			return nil, a.routeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "queue", strconv.FormatInt(q.ID, 10), q.Name)
		q, _ = a.Store.GetQueue(ctx, q.ID)
		return &QueueOut{Body: q}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/queues/{id}", "update-queue", "Update queue", tag, "admin"),
		func(ctx context.Context, in *QueueUpdateIn) (*QueueOut, error) {
			q, err := a.queueFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveQueue(ctx, &q); err != nil {
				return nil, a.routeErr(ctx, err, "api.error.queue_not_found")
			}
			a.audit(ctx, "update", "queue", strconv.FormatInt(q.ID, 10), q.Name)
			q, _ = a.Store.GetQueue(ctx, q.ID)
			return &QueueOut{Body: q}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/queues/{id}", "delete-queue", "Delete queue", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.refUsed(ctx, "queue", in.ID); err != nil {
				return nil, err
			}
			if err := a.Store.DeleteQueue(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.queue_not_found")
			}
			a.audit(ctx, "delete", "queue", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/queues/{id}/live", "queue-live", "Waiting callers and agent status right now", tag, "read"),
		func(ctx context.Context, in *IDPath) (*QueueLiveOut, error) {
			q, err := a.Store.GetQueue(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.queue_not_found")
			}
			return &QueueLiveOut{Body: a.SIP.QueueLiveState(ctx, q)}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/queues/{id}/stats", "queue-stats", "Statistics and service level", tag, "read"),
		func(ctx context.Context, in *QueueStatsIn) (*QueueStatsOut, error) {
			q, err := a.Store.GetQueue(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.queue_not_found")
			}
			st, err := a.Store.GetQueueStats(ctx, q.ID, q.ServiceLevelSeconds, time.Now().UTC().Add(-time.Duration(in.Hours)*time.Hour))
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out := &QueueStatsOut{}
			out.Body.QueueStats, out.Body.Hours, out.Body.ServiceLevelSeconds = st, in.Hours, q.ServiceLevelSeconds
			return out, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/queues/{id}/agents/{number}", "set-agent-state", "Log agent in/out or pause", tag, "calls"),
		func(ctx context.Context, in *AgentStateIn) (*QueueLiveOut, error) {
			q, err := a.Store.GetQueue(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.queue_not_found")
			}
			n, err := a.Store.SetAgentState(ctx, q.ID, in.Number, in.Body.LoggedIn, in.Body.Paused)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			if n == 0 {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.target_not_found", "target", in.Number)
			}
			a.audit(ctx, "agent", "queue", strconv.FormatInt(q.ID, 10), in.Number)
			q, _ = a.Store.GetQueue(ctx, q.ID)
			live := a.SIP.QueueLiveState(ctx, q)
			return &QueueLiveOut{Body: live}, nil
		})

	const itag = "IVR menus"
	huma.Register(a.huma, op(http.MethodGet, "/ivrs", "list-ivrs", "IVR menus with key mapping", itag, "read"),
		func(ctx context.Context, _ *struct{}) (*IVRListOut, error) {
			list, err := a.Store.ListIVRs(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &IVRListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/ivrs/{id}", "get-ivr", "Get an IVR menu", itag, "read"),
		func(ctx context.Context, in *IDPath) (*IVROut, error) {
			v, err := a.Store.GetIVR(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.ivr_not_found")
			}
			return &IVROut{Body: v}, nil
		})
	ic := op(http.MethodPost, "/ivrs", "create-ivr", "Create IVR menu", itag, "admin")
	ic.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, ic, func(ctx context.Context, in *IVRCreateIn) (*IVROut, error) {
		v, err := a.ivrFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveIVR(ctx, &v); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "ivr", strconv.FormatInt(v.ID, 10), v.Name)
		v, _ = a.Store.GetIVR(ctx, v.ID)
		return &IVROut{Body: v}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/ivrs/{id}", "update-ivr", "Update IVR menu", itag, "admin"),
		func(ctx context.Context, in *IVRUpdateIn) (*IVROut, error) {
			v, err := a.ivrFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveIVR(ctx, &v); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.ivr_not_found")
			}
			a.audit(ctx, "update", "ivr", strconv.FormatInt(v.ID, 10), v.Name)
			v, _ = a.Store.GetIVR(ctx, v.ID)
			return &IVROut{Body: v}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/ivrs/{id}", "delete-ivr", "Delete IVR menu", itag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.refUsed(ctx, "ivr", in.ID); err != nil {
				return nil, err
			}
			if err := a.Store.DeleteIVR(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.ivr_not_found")
			}
			a.audit(ctx, "delete", "ivr", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/ivrs/{id}/simulate", "simulate-ivr", "Test call simulator: run through the menu with inputs", itag, "read"),
		func(ctx context.Context, in *IVRSimIn) (*IVRSimOut, error) {
			steps, res, err := a.SIP.SimulateIVR(ctx, in.ID, in.Body.Language, in.Body.Inputs)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.ivr_not_found")
			}
			out := &IVRSimOut{}
			out.Body.Steps, out.Body.Result = steps, res
			if out.Body.Steps == nil {
				out.Body.Steps = []sipcore.SimStep{}
			}
			return out, nil
		})
}
