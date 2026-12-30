package sip

import (
	"context"
	"strconv"
	"strings"
	"time"

	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
)

// ivrIO separates the flow of an IVR menu from the phone so that the same
// flow can run in the test call simulator.
type ivrIO interface {
	// play plays a custom prompt (id) or the system prompt key; with
	// interrupt a key aborts it and is returned.
	play(ctx context.Context, id *int64, key string, interrupt bool) (rune, error)
	readDigit(ctx context.Context, timeout time.Duration) (rune, error)
	readMore(ctx context.Context, first rune) (string, error)
	setLang(lang string)
	note(step SimStep)
}

// SimStep is a step in the test call simulator.
type SimStep struct {
	Type     string `json:"type" enum:"menu,play,input,timeout,invalid,language,goto,back,hangup,direct_dial" doc:"What happened"`
	Menu     string `json:"menu,omitempty"`
	Prompt   string `json:"prompt,omitempty" doc:"Name of the prompt or text of the system prompt"`
	Digits   string `json:"digits,omitempty"`
	Language string `json:"language,omitempty"`
	Target   string `json:"target,omitempty" doc:"Target as type:value, e.g. queue:3"`
	Name     string `json:"name,omitempty" doc:"Display name of the target"`
}

// ivrFlow runs an IVR menu (with submenus) and returns the target the
// caller goes to (nil = hang up). stack holds the parent menus.
func (s *Server) ivrFlow(ctx context.Context, io ivrIO, v store.IVR, stack *[]store.IVR) *dest {
	for depth := 0; depth < 20; depth++ {
		next, sub, back := s.ivrMenu(ctx, io, v)
		switch {
		case back:
			if len(*stack) == 0 {
				continue // no parent menu: repeat this one
			}
			v = (*stack)[len(*stack)-1]
			*stack = (*stack)[:len(*stack)-1]
			continue
		case sub != nil:
			*stack = append(*stack, v)
			v = *sub
			continue
		}
		return next
	}
	return nil
}

// ivrMenu plays a menu and evaluates the input. Returns either a
// target, a submenu or "back".
func (s *Server) ivrMenu(ctx context.Context, io ivrIO, v store.IVR) (next *dest, sub *store.IVR, back bool) {
	if v.Language != "" {
		io.setLang(v.Language)
	}
	io.note(SimStep{Type: "menu", Menu: v.Name})
	tries := 0
	timeout := time.Duration(max(v.TimeoutSeconds, 1)) * time.Second
	fail := func(key string, custom *int64) bool {
		tries++
		if _, err := io.play(ctx, custom, key, false); err != nil {
			return false
		}
		return tries <= v.Retries
	}
	for ctx.Err() == nil {
		d, err := io.play(ctx, v.PromptID, "", true)
		if err != nil {
			return nil, nil, false
		}
		if d == 0 {
			if d, err = io.readDigit(ctx, timeout); err != nil {
				return nil, nil, false
			}
		}
		if d == 0 {
			io.note(SimStep{Type: "timeout"})
			if !fail("ivr_no_input", nil) {
				return s.ivrTimeout(ctx, io, v), nil, false
			}
			continue
		}
		digits := string(d)
		var opt *store.IVROption
		for i := range v.Options {
			if v.Options[i].Digit == digits {
				opt = &v.Options[i]
			}
		}
		// direct dial: wait for more digits
		if v.DirectDial && d >= '0' && d <= '9' {
			more, err := io.readMore(ctx, d)
			if err != nil {
				return nil, nil, false
			}
			if len(more) > 1 {
				io.note(SimStep{Type: "input", Digits: more})
				if dd, code := s.resolve(ctx, more, nil, true); code == 0 && dd.kind != destExternal {
					io.note(SimStep{Type: "direct_dial", Target: dd.kind + ":" + dd.party.Number, Name: dd.party.Name})
					return &dd, nil, false
				}
				io.note(SimStep{Type: "invalid", Digits: more})
				if !fail("ivr_invalid", v.InvalidPromptID) {
					return s.ivrTimeout(ctx, io, v), nil, false
				}
				continue
			}
		}
		io.note(SimStep{Type: "input", Digits: digits})
		if opt == nil {
			io.note(SimStep{Type: "invalid", Digits: digits})
			if !fail("ivr_invalid", v.InvalidPromptID) {
				return s.ivrTimeout(ctx, io, v), nil, false
			}
			continue
		}
		switch opt.ActionType {
		case "repeat":
			continue
		case "back":
			io.note(SimStep{Type: "back"})
			return nil, nil, true
		case "hangup":
			io.note(SimStep{Type: "hangup"})
			_, _ = io.play(ctx, nil, "goodbye", false)
			return nil, nil, false
		case "language":
			lang := prompts.Lang(opt.Target)
			io.setLang(lang)
			v.Language = lang
			io.note(SimStep{Type: "language", Language: lang})
			continue
		case destIVR:
			id, _ := strconv.ParseInt(opt.Target, 10, 64)
			m, err := s.st.GetIVR(ctx, id)
			if err != nil {
				io.note(SimStep{Type: "invalid", Digits: digits})
				continue
			}
			io.note(SimStep{Type: "goto", Target: "ivr:" + opt.Target, Name: m.Name})
			return nil, &m, false
		}
		t, code := s.resolveTarget(ctx, opt.ActionType, opt.Target)
		if code != 0 {
			io.note(SimStep{Type: "invalid", Digits: digits, Target: opt.ActionType + ":" + opt.Target})
			if !fail("ivr_invalid", v.InvalidPromptID) {
				return s.ivrTimeout(ctx, io, v), nil, false
			}
			continue
		}
		io.note(SimStep{Type: "goto", Target: opt.ActionType + ":" + opt.Target, Name: t.party.Name})
		return &t, nil, false
	}
	return nil, nil, false
}

// ivrTimeout: target after all repetitions.
func (s *Server) ivrTimeout(ctx context.Context, io ivrIO, v store.IVR) *dest {
	if v.TimeoutType != "" && v.TimeoutTarget != "" {
		if d, code := s.resolveTarget(ctx, v.TimeoutType, v.TimeoutTarget); code == 0 {
			io.note(SimStep{Type: "goto", Target: v.TimeoutType + ":" + v.TimeoutTarget, Name: d.party.Name})
			return &d
		}
	}
	io.note(SimStep{Type: "hangup"})
	_, _ = io.play(ctx, nil, "goodbye", false)
	return nil
}

// runIVR: real phone.
func (as *appSession) runIVR(d dest) *dest {
	var stack []store.IVR
	return as.s.ivrFlow(as.ctx, phoneIO{as}, *d.ivr, &stack)
}

type phoneIO struct{ as *appSession }

func (p phoneIO) play(ctx context.Context, id *int64, key string, interrupt bool) (rune, error) {
	a := p.as.prompt(id, key)
	if len(a) == 0 {
		return 0, ctx.Err()
	}
	return p.as.sess.Play(ctx, media.Clip(a), interrupt)
}
func (p phoneIO) readDigit(ctx context.Context, t time.Duration) (rune, error) {
	return p.as.sess.ReadDigit(ctx, t)
}
func (p phoneIO) readMore(ctx context.Context, first rune) (string, error) {
	return p.as.sess.ReadDigits(ctx, first, 6, 0, 2*time.Second)
}
func (p phoneIO) setLang(l string) { p.as.lang = prompts.Lang(l) }
func (p phoneIO) note(SimStep)     {}

// --- test call simulator ---

// SimulateIVR runs through an IVR menu with given inputs. Each
// input is a key or digit sequence; "" means: press nothing.
func (s *Server) SimulateIVR(ctx context.Context, id int64, lang string, inputs []string) ([]SimStep, *SimStep, error) {
	v, err := s.st.GetIVR(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sim := &simIO{s: s, lang: prompts.Lang(lang), inputs: inputs}
	var stack []store.IVR
	d := s.ivrFlow(ctx, sim, v, &stack)
	var result *SimStep
	if d != nil {
		target := d.kind + ":" + d.party.Number
		switch d.kind {
		case destQueue:
			target = "queue:" + strconv.FormatInt(d.queue.ID, 10)
		case destIVR:
			target = "ivr:" + strconv.FormatInt(d.ivr.ID, 10)
		case destVoicemail:
			target = "voicemail:" + strconv.FormatInt(d.mailbox.ID, 10)
		case destGroup:
			target = "group:" + strconv.FormatInt(d.group.ID, 10)
		case destChain:
			target = "chain:" + strconv.FormatInt(d.chain.ID, 10)
		}
		result = &SimStep{Type: "goto", Target: target, Name: d.party.Name, Language: sim.lang}
	} else {
		result = &SimStep{Type: "hangup", Language: sim.lang}
	}
	return sim.steps, result, nil
}

type simIO struct {
	s       *Server
	lang    string
	inputs  []string
	pending string // rest of a digit sequence
	steps   []SimStep
	reads   int
}

func (m *simIO) play(ctx context.Context, id *int64, key string, interrupt bool) (rune, error) {
	name := ""
	if id != nil && *id != 0 {
		if p, err := m.s.st.GetPrompt(ctx, *id); err == nil {
			name = p.Name
		}
	}
	if name == "" && key != "" {
		name = prompts.TextOf(key, m.lang)
	}
	if name != "" {
		m.steps = append(m.steps, SimStep{Type: "play", Prompt: name, Language: m.lang})
	}
	return 0, nil
}

func (m *simIO) readDigit(ctx context.Context, _ time.Duration) (rune, error) {
	m.reads++
	if m.reads > 200 {
		return 0, context.DeadlineExceeded
	}
	if m.pending != "" {
		d := rune(m.pending[0])
		m.pending = m.pending[1:]
		return d, nil
	}
	if len(m.inputs) == 0 {
		// no more inputs: like a caller who presses nothing; after the
		// repetitions the timeout target applies
		return 0, nil
	}
	in := strings.TrimSpace(m.inputs[0])
	m.inputs = m.inputs[1:]
	if in == "" {
		return 0, nil
	}
	m.pending = in[1:]
	return rune(in[0]), nil
}

func (m *simIO) readMore(ctx context.Context, first rune) (string, error) {
	out := string(first) + m.pending
	m.pending = ""
	return out, nil
}

func (m *simIO) setLang(l string) { m.lang = prompts.Lang(l) }
func (m *simIO) note(st SimStep)  { m.steps = append(m.steps, st) }
