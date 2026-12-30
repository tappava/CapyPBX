package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

// Feature codes (configurable) and the block list for inbound callers.

type FeatureCodesOut struct{ Body []store.FeatureCode }

// FeatureCodeFields changes one feature code.
type FeatureCodeFields struct {
	Feature string `json:"feature" example:"forward_always"`
	Code    string `json:"code" example:"*21"`
	Enabled bool   `json:"enabled"`
}

type FeatureCodesIn struct{ Body []FeatureCodeFields }

type BlockListOut struct{ Body []store.BlockEntry }
type BlockEntryOut struct{ Body store.BlockEntry }

// BlockEntryFields are the writable fields of a block list entry.
type BlockEntryFields struct {
	Pattern    string     `json:"pattern" minLength:"1" maxLength:"40" example:"+49900*" doc:"Number in any format, or the start of numbers followed by *"`
	Action     string     `json:"action,omitempty" required:"false" enum:"reject,announce,target" default:"reject" doc:"reject = decline (nothing rings), announce = play a short message, target = send to a target"`
	TargetType string     `json:"target_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external"`
	Target     string     `json:"target,omitempty" required:"false"`
	Note       string     `json:"note,omitempty" required:"false" maxLength:"200"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty" required:"false"`
}

type BlockEntryCreateIn struct{ Body BlockEntryFields }
type BlockEntryUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body BlockEntryFields
}

type AnonymousPolicyOut struct{ Body store.AnonymousPolicy }
type AnonymousPolicyIn struct{ Body store.AnonymousPolicy }

var blockPatternRE = regexp.MustCompile(`^\+?[0-9]{0,30}\*?$`)

func (a *API) featureCodeErr(ctx context.Context, err error) error {
	var fe *store.FeatureCodeError
	if errors.As(err, &fe) {
		switch {
		case errors.Is(err, store.ErrFeatureCodeConflict):
			return a.errorf(ctx, http.StatusConflict, "api.error.feature_code_conflict", "feature", a.msg(ctx, "fc."+fe.Feature), "other", a.msg(ctx, "fc."+fe.Other))
		case errors.Is(err, store.ErrFeatureUnknown):
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.feature_unknown", "feature", fe.Feature)
		default:
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.feature_code_invalid", "feature", a.msg(ctx, "fc."+fe.Feature))
		}
	}
	return a.storeErr(ctx, err, "")
}

// featureCodesChanged reloads the codes in the SIP core and lets the phones
// fetch keys that use them.
func (a *API) featureCodesChanged(ctx context.Context, codes []store.FeatureCode) {
	if a.SIP != nil {
		a.SIP.ReloadFeatureCodes(ctx)
		if exts, err := a.Store.ListExtensions(ctx); err == nil {
			for _, e := range exts {
				go a.SIP.CheckSync(context.WithoutCancel(ctx), e.Number, "", false)
			}
		}
	}
	a.Bus.Publish(events.FeatureCodes, codes)
}

func (a *API) blockFrom(ctx context.Context, f BlockEntryFields) (store.BlockEntry, error) {
	b := store.BlockEntry{Pattern: strings.ReplaceAll(strings.TrimSpace(f.Pattern), " ", ""), Action: f.Action, TargetType: f.TargetType,
		Target: strings.TrimSpace(f.Target), Note: strings.TrimSpace(f.Note), ExpiresAt: f.ExpiresAt}
	b.Pattern = strings.NewReplacer("-", "", "/", "", "(", "", ")", "").Replace(b.Pattern)
	if b.Pattern == "" || !blockPatternRE.MatchString(b.Pattern) {
		return b, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_block_pattern")
	}
	if b.Action == "" {
		b.Action = store.BlockReject
	}
	if b.Action == store.BlockTarget {
		if err := a.checkTarget(ctx, b.TargetType, b.Target); err != nil {
			return b, err
		}
	} else {
		b.TargetType, b.Target = "", ""
	}
	return b, nil
}

func (a *API) registerFeatures() {
	const tagFC, tagBL = "Feature codes", "Block list"
	huma.Register(a.huma, op(http.MethodGet, "/feature-codes", "list-feature-codes", "Feature codes dialed on the phones", tagFC, "read"),
		func(ctx context.Context, _ *struct{}) (*FeatureCodesOut, error) {
			codes, err := a.Store.FeatureCodes(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &FeatureCodesOut{Body: codes}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/feature-codes", "set-feature-codes", "Change feature codes (only the features sent)", tagFC, "admin"),
		func(ctx context.Context, in *FeatureCodesIn) (*FeatureCodesOut, error) {
			list := make([]store.FeatureCode, 0, len(in.Body))
			var parts []string
			for _, f := range in.Body {
				list = append(list, store.FeatureCode{Feature: f.Feature, Code: strings.TrimSpace(f.Code), Enabled: f.Enabled})
				state := f.Code
				if !f.Enabled {
					state += " (off)"
				}
				parts = append(parts, f.Feature+"="+state)
			}
			codes, err := a.Store.SetFeatureCodes(ctx, list)
			if err != nil {
				return nil, a.featureCodeErr(ctx, err)
			}
			a.audit(ctx, "update", "feature_codes", "", strings.Join(parts, ","))
			a.featureCodesChanged(ctx, codes)
			return &FeatureCodesOut{Body: codes}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/feature-codes/reset", "reset-feature-codes", "Restore the factory feature codes", tagFC, "admin"),
		func(ctx context.Context, _ *struct{}) (*FeatureCodesOut, error) {
			codes, err := a.Store.ResetFeatureCodes(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "feature_codes", "", "reset")
			a.featureCodesChanged(ctx, codes)
			return &FeatureCodesOut{Body: codes}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/blocklist", "list-blocklist", "Blocked callers", tagBL, "read"),
		func(ctx context.Context, _ *struct{}) (*BlockListOut, error) {
			list, err := a.Store.ListBlockEntries(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &BlockListOut{Body: list}, nil
		})

	create := op(http.MethodPost, "/blocklist", "create-blocklist-entry", "Block a caller", tagBL, "admin")
	create.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, create,
		func(ctx context.Context, in *BlockEntryCreateIn) (*BlockEntryOut, error) {
			b, err := a.blockFrom(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.CreateBlockEntry(ctx, &b); err != nil {
				if errors.Is(err, store.ErrConflict) {
					return nil, a.errorf(ctx, http.StatusConflict, "api.error.block_exists")
				}
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "blocklist", b.Pattern, b.Action)
			a.Bus.Publish(events.BlocklistChanged, b)
			return &BlockEntryOut{Body: b}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/blocklist/{id}", "update-blocklist-entry", "Change a block list entry", tagBL, "admin"),
		func(ctx context.Context, in *BlockEntryUpdateIn) (*BlockEntryOut, error) {
			old, err := a.Store.GetBlockEntry(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.block_not_found")
			}
			b, err := a.blockFrom(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			b.ID, b.Hits, b.LastHitAt, b.CreatedAt = old.ID, old.Hits, old.LastHitAt, old.CreatedAt
			if err := a.Store.UpdateBlockEntry(ctx, &b); err != nil {
				if errors.Is(err, store.ErrConflict) {
					return nil, a.errorf(ctx, http.StatusConflict, "api.error.block_exists")
				}
				return nil, a.storeErr(ctx, err, "api.error.block_not_found")
			}
			a.audit(ctx, "update", "blocklist", b.Pattern, b.Action)
			a.Bus.Publish(events.BlocklistChanged, b)
			return &BlockEntryOut{Body: b}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/blocklist/{id}", "delete-blocklist-entry", "Remove a block list entry", tagBL, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			b, err := a.Store.GetBlockEntry(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.block_not_found")
			}
			if err := a.Store.DeleteBlockEntry(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.block_not_found")
			}
			a.audit(ctx, "delete", "blocklist", b.Pattern, "")
			a.Bus.Publish(events.BlocklistChanged, map[string]any{"id": b.ID, "deleted": true})
			return &Empty{}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/blocklist/anonymous", "get-anonymous-policy", "What happens to callers without a number", tagBL, "read"),
		func(ctx context.Context, _ *struct{}) (*AnonymousPolicyOut, error) {
			p, err := a.Store.GetAnonymousPolicy(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &AnonymousPolicyOut{Body: p}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/blocklist/anonymous", "set-anonymous-policy", "Set what happens to callers without a number", tagBL, "admin"),
		func(ctx context.Context, in *AnonymousPolicyIn) (*AnonymousPolicyOut, error) {
			p := in.Body
			p.Target = strings.TrimSpace(p.Target)
			if p.Action == store.BlockTarget {
				if err := a.checkTarget(ctx, p.TargetType, p.Target); err != nil {
					return nil, err
				}
			} else {
				p.TargetType, p.Target = "", ""
			}
			if p.ScheduleID != nil && *p.ScheduleID == 0 {
				p.ScheduleID = nil
			}
			if p.ScheduleID != nil {
				if _, err := a.Store.GetSchedule(ctx, *p.ScheduleID); err != nil {
					return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.schedule_not_found")
				}
			}
			if err := a.Store.SetAnonymousPolicy(ctx, p); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "blocklist_anonymous", "", p.Action)
			a.Bus.Publish(events.BlocklistChanged, map[string]any{"anonymous": p})
			return &AnonymousPolicyOut{Body: p}, nil
		})
}
