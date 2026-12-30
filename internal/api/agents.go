package api

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/auth"
	"capypbx/internal/events"
	"capypbx/internal/mcp"
	"capypbx/internal/store"
)

// AgentSettings are the settings of the access for AI agents.
type AgentSettings struct {
	mcp.Settings
	URL      string `json:"url" readOnly:"true" required:"false" doc:"Address for programs in the local network"`
	Platform string `json:"platform" readOnly:"true" required:"false" enum:"windows,darwin,linux" doc:"Operating system the Claude Desktop extension from /agents/bundle works on"`
}

type AgentSettingsOut struct{ Body AgentSettings }

type AgentListOut struct{ Body []store.AIAgent }

type AgentOut struct{ Body store.AIAgent }

// AgentFields are the editable fields of an agent.
type AgentFields struct {
	Name       string `json:"name" minLength:"1" maxLength:"100" example:"Claude Code on Anna's PC"`
	CanChange  bool   `json:"can_change" required:"false" doc:"May make harmless changes right away"`
	CanPropose bool   `json:"can_propose" required:"false" doc:"May prepare further changes for approval"`
}

type AgentCreateOut struct {
	Body struct {
		store.AIAgent
		Key string `json:"key" doc:"The key in plain text. Shown only this once. It works for MCP only, not for this API."`
	}
}

type AgentChangeOut struct{ Body store.AIChange }

// agentURL is where agents reach MCP, from the address the browser used.
func (a *API) agentURL(ctx context.Context) string {
	h, _ := ctx.Value(keyHost).(string)
	host := a.provHost(ctx)
	if _, port, err := net.SplitHostPort(h); err == nil && port != "80" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "http://" + host + mcp.Path
}

func (a *API) registerAgents() {
	const tag = "AI agents"
	settings := func(ctx context.Context) (*AgentSettingsOut, error) {
		s, err := a.MCP.Settings(ctx)
		if err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		return &AgentSettingsOut{Body: AgentSettings{Settings: s, URL: a.agentURL(ctx), Platform: runtime.GOOS}}, nil
	}
	huma.Register(a.huma, op(http.MethodGet, "/agents/settings", "get-agent-settings", "Settings of the access for AI agents (MCP, local network only)", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*AgentSettingsOut, error) { return settings(ctx) })
	huma.Register(a.huma, op(http.MethodPut, "/agents/settings", "set-agent-settings", "Switch the access for AI agents on or off", tag, "admin"),
		func(ctx context.Context, in *struct{ Body AgentSettings }) (*AgentSettingsOut, error) {
			if err := a.MCP.SetSettings(ctx, in.Body.Settings); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "agent_settings", "", "enabled="+strconv.FormatBool(in.Body.Enabled)+" mask_numbers="+strconv.FormatBool(in.Body.MaskNumbers)+
				" changes_per_hour="+strconv.Itoa(in.Body.ChangesPerHour))
			return settings(ctx)
		})

	changed := func(id int64) { a.Bus.Publish(events.AgentChanged, map[string]any{"agent_id": id}) }
	huma.Register(a.huma, op(http.MethodGet, "/agents", "list-agents", "AI agents", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*AgentListOut, error) {
			l, err := a.Store.ListAIAgents(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &AgentListOut{Body: l}, nil
		})
	create := op(http.MethodPost, "/agents", "create-agent", "Allow an AI agent (returns its key once)", tag, "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create,
		func(ctx context.Context, in *struct{ Body AgentFields }) (*AgentCreateOut, error) {
			name := strings.TrimSpace(in.Body.Name)
			if name == "" {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.name_required")
			}
			var by int64
			if p := auth.FromContext(ctx); p.Kind == "user" {
				by = p.ID
			}
			key, g, err := a.Auth.CreateAgentKey(ctx, store.AIAgent{Name: name, CanChange: in.Body.CanChange, CanPropose: in.Body.CanPropose}, by)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "agent", strconv.FormatInt(g.ID, 10), agentDetails(g))
			changed(g.ID)
			out := &AgentCreateOut{}
			out.Body.AIAgent, out.Body.Key = g, key
			return out, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/agents/{id}", "update-agent", "Change the name and permissions of an AI agent", tag, "admin"),
		func(ctx context.Context, in *struct {
			IDPath
			Body AgentFields
		}) (*AgentOut, error) {
			g := store.AIAgent{ID: in.ID, Name: strings.TrimSpace(in.Body.Name), CanChange: in.Body.CanChange, CanPropose: in.Body.CanPropose}
			if g.Name == "" {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.name_required")
			}
			if err := a.Store.UpdateAIAgent(ctx, g); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.agent_not_found")
			}
			a.audit(ctx, "update", "agent", strconv.FormatInt(g.ID, 10), agentDetails(g))
			changed(g.ID)
			g, err := a.Store.GetAIAgent(ctx, g.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.agent_not_found")
			}
			return &AgentOut{Body: g}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/agents/{id}", "revoke-agent", "Revoke the key of an AI agent and reject its open requests", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.RevokeAIAgent(ctx, in.ID, auth.FromContext(ctx).Name); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.agent_not_found")
			}
			a.audit(ctx, "delete", "agent", strconv.FormatInt(in.ID, 10), "")
			changed(in.ID)
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/agents/changes", "list-agent-changes", "What AI agents changed or want to change, newest first", tag, "admin"),
		func(ctx context.Context, in *struct {
			Status string `query:"status" enum:",pending,done,rejected,expired,failed,undone"`
			Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
		}) (*struct{ Body []store.AIChange }, error) {
			l, err := a.Store.ListAIChanges(ctx, 0, in.Status, in.Limit)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &struct{ Body []store.AIChange }{Body: l}, nil
		})
	decided := func(ctx context.Context, action string, c store.AIChange, err error) (*AgentChangeOut, error) {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return nil, a.errorf(ctx, http.StatusNotFound, "api.error.agent_change_not_found")
		case errors.Is(err, mcp.ErrNotPending):
			return nil, a.errorf(ctx, http.StatusConflict, "api.error.agent_change_not_pending")
		case errors.Is(err, mcp.ErrNoUndo):
			return nil, a.errorf(ctx, http.StatusConflict, "api.error.agent_change_no_undo")
		case err != nil:
			return nil, a.errorf(ctx, http.StatusConflict, "api.error.agent_change_failed", "error", err.Error())
		}
		a.audit(ctx, action, "agent_change", strconv.FormatInt(c.ID, 10), c.AgentName+": "+c.Kind+" ("+c.Status+")")
		return &AgentChangeOut{Body: c}, nil
	}
	huma.Register(a.huma, op(http.MethodPost, "/agents/changes/{id}/approve", "approve-agent-change", "Approve a change that an AI agent prepared (signed-in users only, not with an API key)", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*AgentChangeOut, error) {
			// An agent that got hold of an API key must not approve its own requests.
			if auth.FromContext(ctx).Kind != "user" {
				return nil, a.errorf(ctx, http.StatusForbidden, "api.error.agent_approve_user")
			}
			c, err := a.MCP.Approve(ctx, in.ID, auth.FromContext(ctx), remoteIP(ctx))
			return decided(ctx, "approve", c, err)
		})
	huma.Register(a.huma, op(http.MethodPost, "/agents/changes/{id}/reject", "reject-agent-change", "Reject a change that an AI agent prepared", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*AgentChangeOut, error) {
			c, err := a.MCP.Reject(ctx, in.ID, auth.FromContext(ctx))
			return decided(ctx, "reject", c, err)
		})
	huma.Register(a.huma, op(http.MethodPost, "/agents/changes/{id}/undo", "undo-agent-change", "Undo a change by an AI agent", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*AgentChangeOut, error) {
			c, err := a.MCP.Undo(ctx, in.ID, auth.FromContext(ctx), remoteIP(ctx))
			return decided(ctx, "undo", c, err)
		})

	huma.Register(a.huma, op(http.MethodGet, "/agents/bundle", "get-agent-bundle", "Extension for Claude Desktop (.mcpb) for the operating system the PBX runs on", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*struct {
			ContentType        string `header:"Content-Type"`
			ContentDisposition string `header:"Content-Disposition"`
			Body               []byte
		}, error) {
			exe, err := os.Executable()
			var b bytes.Buffer
			if err == nil {
				err = mcp.WriteBundle(&b, exe, a.agentURL(ctx), a.Version)
			}
			if err != nil {
				a.Log.Error("build claude desktop extension", "err", err)
				return nil, a.errorf(ctx, http.StatusInternalServerError, "api.error.internal")
			}
			return &struct {
				ContentType        string `header:"Content-Type"`
				ContentDisposition string `header:"Content-Disposition"`
				Body               []byte
			}{"application/zip", `attachment; filename="capypbx-` + runtime.GOOS + `.mcpb"`, b.Bytes()}, nil
		})
}

func agentDetails(g store.AIAgent) string {
	return g.Name + " can_change=" + strconv.FormatBool(g.CanChange) + " can_propose=" + strconv.FormatBool(g.CanPropose)
}
