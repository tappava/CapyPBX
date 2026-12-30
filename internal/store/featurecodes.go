package store

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
)

// Feature codes are dialed on a phone to use a function of the PBX
// (*97 voicemail, *21 forwarding, ...). Every code can be changed or
// switched off; the settings hold only the differences to the defaults.

// Features with a code.
const (
	FeatVoicemail        = "voicemail"         // *97[mailbox]
	FeatRecordPrompt     = "record_prompt"     // *98[prompt id]
	FeatAgentLogin       = "agent_login"       // *45
	FeatAgentLogout      = "agent_logout"      // *46
	FeatAgentPause       = "agent_pause"       // *47
	FeatGroupPickup      = "group_pickup"      // *8
	FeatDirectedPickup   = "directed_pickup"   // **<extension>
	FeatSpeedDial        = "speed_dial"        // *0<nn>
	FeatForwardAlways    = "forward_always"    // *21[target]
	FeatForwardNoAnswer  = "forward_no_answer" // *61[target]
	FeatForwardBusy      = "forward_busy"      // *67[target]
	FeatDND              = "dnd"               // *76
	FeatHideNumberOnce   = "hide_number_once"  // *31<number>
	FeatHideNumberToggle = "hide_number"       // *32
	FeatBlockLastCaller  = "block_last_caller" // *30
	FeatRecordToggle     = "record_toggle"     // *1 during a call
)

// Argument kinds of a feature code.
const (
	ArgNone     = "none"     // the code alone
	ArgOptional = "optional" // code, optionally followed by digits
	ArgRequired = "required" // code followed by digits
	ArgInCall   = "in_call"  // keyed during a call, not dialed
)

// FeatureCode is one feature code.
type FeatureCode struct {
	Feature string `json:"feature" doc:"Function"`
	Code    string `json:"code" example:"*21" doc:"Starts with * or #, then digits, * or #; 2 to 6 characters"`
	Enabled bool   `json:"enabled"`
	Default string `json:"default" doc:"Factory code"`
	Arg     string `json:"arg" enum:"none,optional,required,in_call" doc:"Whether digits follow the code (e.g. the target of a forwarding); in_call = keyed during a call"`
}

// DefaultFeatureCodes are the factory codes in the order the web UI shows them.
var DefaultFeatureCodes = []FeatureCode{
	{Feature: FeatForwardAlways, Code: "*21", Arg: ArgOptional},
	{Feature: FeatForwardNoAnswer, Code: "*61", Arg: ArgOptional},
	{Feature: FeatForwardBusy, Code: "*67", Arg: ArgOptional},
	{Feature: FeatDND, Code: "*76", Arg: ArgNone},
	{Feature: FeatHideNumberOnce, Code: "*31", Arg: ArgRequired},
	{Feature: FeatHideNumberToggle, Code: "*32", Arg: ArgNone},
	{Feature: FeatBlockLastCaller, Code: "*30", Arg: ArgNone},
	{Feature: FeatVoicemail, Code: "*97", Arg: ArgOptional},
	{Feature: FeatRecordPrompt, Code: "*98", Arg: ArgOptional},
	{Feature: FeatAgentLogin, Code: "*45", Arg: ArgNone},
	{Feature: FeatAgentLogout, Code: "*46", Arg: ArgNone},
	{Feature: FeatAgentPause, Code: "*47", Arg: ArgNone},
	{Feature: FeatGroupPickup, Code: "*8", Arg: ArgNone},
	{Feature: FeatDirectedPickup, Code: "**", Arg: ArgRequired},
	{Feature: FeatSpeedDial, Code: "*0", Arg: ArgRequired},
	{Feature: FeatRecordToggle, Code: "*1", Arg: ArgInCall},
}

const featureCodesKey = "feature_codes"

type featureCodeSetting struct {
	Code    string `json:"code"`
	Enabled bool   `json:"enabled"`
}

// FeatureCodes returns all feature codes with their current values.
func (s *Store) FeatureCodes(ctx context.Context) ([]FeatureCode, error) {
	raw, err := s.GetSetting(ctx, featureCodesKey, "")
	if err != nil {
		return nil, err
	}
	saved := map[string]featureCodeSetting{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &saved)
	}
	out := make([]FeatureCode, len(DefaultFeatureCodes))
	for i, d := range DefaultFeatureCodes {
		fc := d
		fc.Default, fc.Enabled = d.Code, true
		fc.Arg = d.Arg
		if v, ok := saved[d.Feature]; ok {
			fc.Code, fc.Enabled = v.Code, v.Enabled
		}
		out[i] = fc
	}
	return out, nil
}

// Errors of ValidateFeatureCodes.
var (
	ErrFeatureCodeInvalid  = errors.New("invalid feature code")
	ErrFeatureCodeConflict = errors.New("feature codes overlap")
	ErrFeatureUnknown      = errors.New("unknown feature")
)

var featureCodeRE = regexp.MustCompile(`^[*#][0-9*#]{1,5}$`)

// FeatureCodeError names the code that failed the check.
type FeatureCodeError struct {
	Err     error
	Feature string
	Other   string // the feature it overlaps with
}

func (e *FeatureCodeError) Error() string { return e.Err.Error() + ": " + e.Feature }
func (e *FeatureCodeError) Unwrap() error { return e.Err }

// ValidateFeatureCodes checks a complete set: valid syntax and no enabled
// code equal to or a prefix of another enabled code. Codes start with * or #,
// so they never collide with extension numbers or trunk prefixes.
func ValidateFeatureCodes(codes []FeatureCode) error {
	known := map[string]bool{}
	for _, d := range DefaultFeatureCodes {
		known[d.Feature] = true
	}
	for _, c := range codes {
		if !known[c.Feature] {
			return &FeatureCodeError{Err: ErrFeatureUnknown, Feature: c.Feature}
		}
		if !featureCodeRE.MatchString(c.Code) {
			return &FeatureCodeError{Err: ErrFeatureCodeInvalid, Feature: c.Feature}
		}
	}
	for i, a := range codes {
		if !a.Enabled {
			continue
		}
		for j, b := range codes {
			if i == j || !b.Enabled || (a.Arg == ArgInCall) != (b.Arg == ArgInCall) {
				continue // in-call codes are keyed during a call: their own namespace
			}
			if strings.HasPrefix(b.Code, a.Code) {
				return &FeatureCodeError{Err: ErrFeatureCodeConflict, Feature: a.Feature, Other: b.Feature}
			}
		}
	}
	return nil
}

// SetFeatureCodes validates and stores codes. Features not in codes keep
// their current value.
func (s *Store) SetFeatureCodes(ctx context.Context, codes []FeatureCode) ([]FeatureCode, error) {
	cur, err := s.FeatureCodes(ctx)
	if err != nil {
		return nil, err
	}
	byFeat := map[string]int{}
	for i, c := range cur {
		byFeat[c.Feature] = i
	}
	for _, c := range codes {
		i, ok := byFeat[c.Feature]
		if !ok {
			return nil, &FeatureCodeError{Err: ErrFeatureUnknown, Feature: c.Feature}
		}
		cur[i].Code, cur[i].Enabled = strings.TrimSpace(c.Code), c.Enabled
	}
	if err := ValidateFeatureCodes(cur); err != nil {
		return nil, err
	}
	saved := map[string]featureCodeSetting{}
	for _, c := range cur {
		if c.Code != c.Default || !c.Enabled {
			saved[c.Feature] = featureCodeSetting{Code: c.Code, Enabled: c.Enabled}
		}
	}
	b, _ := json.Marshal(saved)
	if err := s.SetSetting(ctx, featureCodesKey, string(b)); err != nil {
		return nil, err
	}
	return cur, nil
}

// ResetFeatureCodes restores the factory codes.
func (s *Store) ResetFeatureCodes(ctx context.Context) ([]FeatureCode, error) {
	if err := s.SetSetting(ctx, featureCodesKey, "{}"); err != nil {
		return nil, err
	}
	return s.FeatureCodes(ctx)
}

// FeatureCodeMap maps feature -> code for the enabled codes.
func FeatureCodeMap(codes []FeatureCode) map[string]string {
	m := map[string]string{}
	for _, c := range codes {
		if c.Enabled {
			m[c.Feature] = c.Code
		}
	}
	return m
}

// MatchFeatureCode finds the feature of a dialed number. arg is what follows
// the code. Longer codes are tried first.
func MatchFeatureCode(codes []FeatureCode, dialed string) (feature, arg string, ok bool) {
	sorted := make([]FeatureCode, 0, len(codes))
	for _, c := range codes {
		if c.Enabled && c.Code != "" && c.Arg != ArgInCall {
			sorted = append(sorted, c)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].Code) > len(sorted[j].Code) })
	for _, c := range sorted {
		if !strings.HasPrefix(dialed, c.Code) {
			continue
		}
		rest := dialed[len(c.Code):]
		switch {
		case rest == "" && c.Arg != ArgRequired:
			return c.Feature, "", true
		case rest != "" && c.Arg != ArgNone:
			return c.Feature, rest, true
		}
	}
	return "", "", false
}
