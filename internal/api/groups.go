package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/store"
)

var internalNumberRE = regexp.MustCompile(`^[1-9][0-9]{1,5}$`)

// GroupFields describes a group.
type GroupFields struct {
	Name        string   `json:"name" minLength:"1" maxLength:"100" example:"Sales"`
	Number      string   `json:"number,omitempty" required:"false" example:"600" doc:"Dialable internally, 2 to 6 digits, empty = none"`
	Strategy    string   `json:"strategy,omitempty" required:"false" enum:"simultaneous,sequential,longest_idle,round_robin" default:"simultaneous"`
	RingSeconds int      `json:"ring_seconds,omitempty" required:"false" minimum:"5" maximum:"300" default:"20" doc:"Ring time per member (not for simultaneous)"`
	Members     []string `json:"members" doc:"Extension numbers in order"`
}

type GroupListOut struct{ Body []store.Group }
type GroupOut struct{ Body store.Group }
type GroupCreateIn struct{ Body GroupFields }
type GroupUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body GroupFields
}

// ChainFields describes a ring chain.
type ChainFields struct {
	Name   string            `json:"name" minLength:"1" maxLength:"100" example:"Reception"`
	Number string            `json:"number,omitempty" required:"false" example:"700" doc:"Dialable internally, 2 to 6 digits, empty = none"`
	Steps  []store.ChainStep `json:"steps" maxItems:"20"`
}

type ChainListOut struct{ Body []store.Chain }
type ChainOut struct{ Body store.Chain }
type ChainCreateIn struct{ Body ChainFields }
type ChainUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body ChainFields
}

// checkNumber checks whether an internally dialable number is free.
func (a *API) checkNumber(ctx context.Context, number, self string) error {
	if number == "" {
		return nil
	}
	if !internalNumberRE.MatchString(number) {
		return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_number")
	}
	owner, err := a.Store.NumberOwner(ctx, number)
	if err != nil {
		return a.storeErr(ctx, err, "")
	}
	if owner != "" && owner != self {
		return a.errorf(ctx, http.StatusConflict, "api.error.number_taken")
	}
	return nil
}

func (a *API) groupFrom(ctx context.Context, id int64, f GroupFields) (store.Group, error) {
	g := store.Group{ID: id, Name: strings.TrimSpace(f.Name), Number: strings.TrimSpace(f.Number), Strategy: f.Strategy, RingSeconds: f.RingSeconds, Members: []string{}}
	if g.Strategy == "" {
		g.Strategy = store.StrategySimultaneous
	}
	if g.RingSeconds == 0 {
		g.RingSeconds = 20
	}
	seen := map[string]bool{}
	for _, m := range f.Members {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		if _, err := a.Store.GetExtensionByNumber(ctx, m); err != nil {
			return g, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", m)
		}
		seen[m] = true
		g.Members = append(g.Members, m)
	}
	return g, a.checkNumber(ctx, g.Number, "group:"+strconv.FormatInt(id, 10))
}

func (a *API) chainFrom(ctx context.Context, id int64, f ChainFields) (store.Chain, error) {
	c := store.Chain{ID: id, Name: strings.TrimSpace(f.Name), Number: strings.TrimSpace(f.Number), Steps: []store.ChainStep{}}
	for _, st := range f.Steps {
		st.Target = strings.TrimSpace(st.Target)
		if st.Seconds == 0 {
			st.Seconds = 20
		}
		if st.TargetType == "chain" {
			return c, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
		}
		if err := a.checkTarget(ctx, st.TargetType, st.Target); err != nil {
			return c, err
		}
		c.Steps = append(c.Steps, st)
	}
	return c, a.checkNumber(ctx, c.Number, "chain:"+strconv.FormatInt(id, 10))
}

func (a *API) registerGroups() {
	const tag = "Groups and chains"
	huma.Register(a.huma, op(http.MethodGet, "/groups", "list-groups", "Groups with members", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*GroupListOut, error) {
			list, err := a.Store.ListGroups(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &GroupListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/groups/{id}", "get-group", "Get a group", tag, "read"),
		func(ctx context.Context, in *IDPath) (*GroupOut, error) {
			g, err := a.Store.GetGroup(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.group_not_found")
			}
			return &GroupOut{Body: g}, nil
		})
	gc := op(http.MethodPost, "/groups", "create-group", "Create group", tag, "admin")
	gc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, gc, func(ctx context.Context, in *GroupCreateIn) (*GroupOut, error) {
		g, err := a.groupFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveGroup(ctx, &g); err != nil {
			return nil, a.routeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "group", strconv.FormatInt(g.ID, 10), g.Name)
		return &GroupOut{Body: g}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/groups/{id}", "update-group", "Update group", tag, "admin"),
		func(ctx context.Context, in *GroupUpdateIn) (*GroupOut, error) {
			g, err := a.groupFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveGroup(ctx, &g); err != nil {
				return nil, a.routeErr(ctx, err, "api.error.group_not_found")
			}
			a.audit(ctx, "update", "group", strconv.FormatInt(g.ID, 10), g.Name)
			g, _ = a.Store.GetGroup(ctx, g.ID)
			return &GroupOut{Body: g}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/groups/{id}", "delete-group", "Delete group", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.refUsed(ctx, "group", in.ID); err != nil {
				return nil, err
			}
			if err := a.Store.DeleteGroup(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.group_not_found")
			}
			a.audit(ctx, "delete", "group", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/ringchains", "list-ringchains", "Ring chains", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*ChainListOut, error) {
			list, err := a.Store.ListChains(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &ChainListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/ringchains/{id}", "get-ringchain", "Get a ring chain", tag, "read"),
		func(ctx context.Context, in *IDPath) (*ChainOut, error) {
			c, err := a.Store.GetChain(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.chain_not_found")
			}
			return &ChainOut{Body: c}, nil
		})
	cc := op(http.MethodPost, "/ringchains", "create-ringchain", "Create ring chain", tag, "admin")
	cc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, cc, func(ctx context.Context, in *ChainCreateIn) (*ChainOut, error) {
		c, err := a.chainFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SaveChain(ctx, &c); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "ringchain", strconv.FormatInt(c.ID, 10), c.Name)
		return &ChainOut{Body: c}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/ringchains/{id}", "update-ringchain", "Update ring chain", tag, "admin"),
		func(ctx context.Context, in *ChainUpdateIn) (*ChainOut, error) {
			c, err := a.chainFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveChain(ctx, &c); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.chain_not_found")
			}
			a.audit(ctx, "update", "ringchain", strconv.FormatInt(c.ID, 10), c.Name)
			c, _ = a.Store.GetChain(ctx, c.ID)
			return &ChainOut{Body: c}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/ringchains/{id}", "delete-ringchain", "Delete ring chain", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.refUsed(ctx, "chain", in.ID); err != nil {
				return nil, err
			}
			if err := a.Store.DeleteChain(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.chain_not_found")
			}
			a.audit(ctx, "delete", "ringchain", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
}

// refUsed prevents deleting groups/chains that something still points to.
