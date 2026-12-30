package sip

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/pion/sdp/v3"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
)

// The PBX answers calls itself: IVR menus, queues, voicemail
// and feature codes. For this it replaces the free side of the call
// in the RTP relay with a media session (prompts, music, recording, keys).

// SetDefaultLanguage sets the language for external callers.
func (s *Server) SetDefaultLanguage(lang string) { s.defaultLang = prompts.Lang(lang) }

// answerLocal answers a new call itself and starts the target d.
// Returns the result for the call log.
func (s *Server) answerLocal(call *Call, req *sip.Request, dlgA *sipgo.DialogServerSession, legA *leg, offer *sdp.SessionDescription, d dest, log *slog.Logger) string {
	ans := cloneSDP(offer)
	m := audioMedia(ans)
	codec := ""
	if m != nil {
		for _, pt := range m.MediaName.Formats {
			if c := codecOf(m, pt); media.Supported(c) {
				codec = c
				break
			}
		}
	}
	if codec == "" {
		log.Info("no codec for prompts (g722, pcma or pcmu required)")
		_ = dlgA.Respond(488, "Not Acceptable Here", nil)
		return "failed"
	}
	_, _ = filterCodecs(ans, []string{codec})
	base := cloneSDP(ans) // basis for later offers to agents/targets
	rewriteMedia(ans, s.localIPFor(req.Source()), call.relay.SockA.Port)
	setDirection(ans, "sendrecv")
	legA.mu.Lock()
	legA.ver.stamp(ans)
	legA.sdp = ans
	legA.mu.Unlock()
	body, _ := ans.Marshal()

	call.mu.Lock()
	call.Codec = codec
	call.lastSDP["b"] = base
	call.To = d.party
	call.toExt = false
	call.path = append(call.path, d.party.Number)
	call.mu.Unlock()

	now := time.Now().UTC()
	call.answeredAt.Store(&now)
	call.relay.Start()
	log.Info("pbx answers", "target", d.kind, "name", d.party.Name, "codec", codec)
	s.bus.Publish(events.CallAnswered, call.Info())
	call.publishStatus()
	go func() {
		defer close(legA.ready)
		if err := dlgA.RespondSDP(body); err != nil {
			log.Warn("no ack from caller", "err", err)
			call.Hangup("no-ack")
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runLocal(call, "b", d)
	}()
	s.supervise(call, log)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	return "answered"
}

// appSession: the PBX talks to the party on the other side.
type appSession struct {
	s      *Server
	call   *Call
	side   string // side the PBX occupies
	sess   *media.Session
	ctx    context.Context
	lang   string
	caller Party
	ext    *store.Extension // the caller is this extension
	source string           // caller IP (fail2ban)
	log    *slog.Logger
	menus  []dest // IVR menu history for "back"
}

// sessionFor builds a media session to the party opposite side.
// nil if the codec is not supported.
func (s *Server) sessionFor(call *Call, side string) *media.Session {
	call.mu.Lock()
	talker := *call.slot(call.other(side))
	codec := call.Codec
	call.mu.Unlock()
	if talker == nil || !media.Supported(codec) {
		return nil
	}
	talker.mu.Lock()
	sd := talker.sdp
	talker.mu.Unlock()
	if sd == nil {
		return nil
	}
	pt, dtmf := payloadTypes(sd, codec)
	if pt < 0 {
		return nil
	}
	relay := call.relay
	sess := media.NewSession(media.NewCodec(codec, uint8(pt)), dtmf, func(p []byte) { relay.WriteLocal(side, p) })
	relay.AttachLocal(side, sess.Receive)
	return sess
}

// payloadTypes finds the payload types of codec and telephone-event.
func payloadTypes(sd *sdp.SessionDescription, codec string) (pt, dtmf int) {
	pt, dtmf = -1, -1
	m := audioMedia(sd)
	if m == nil {
		return
	}
	for _, f := range m.MediaName.Formats {
		n, err := strconv.Atoi(f)
		if err != nil {
			continue
		}
		switch codecOf(m, f) {
		case codec:
			if pt < 0 {
				pt = n
			}
		case "telephone-event":
			if dtmf < 0 {
				dtmf = n
			}
		}
	}
	return
}

// runLocal serves side of a call with target d until it is
// connected or hung up.
func (s *Server) runLocal(call *Call, side string, d dest) {
	log := s.log.With("call", call.ID, "local", d.kind)
	sess := s.sessionFor(call, side)
	if sess == nil {
		log.Warn("prompts not possible (codec)", "codec", call.Codec)
		call.Hangup("codec")
		return
	}
	call.mu.Lock()
	call.local = d.kind
	talker := *call.slot(call.other(side))
	caller, _ := call.partyLocked(call.other(side))
	isExt := (call.other(side) == "a" && call.fromExt) || (call.other(side) == "b" && call.toExt)
	call.mu.Unlock()

	ctx, cancel := context.WithCancel(call.ctx)
	defer cancel()
	stop := context.AfterFunc(talker.ctx(), cancel)
	defer stop()

	as := &appSession{s: s, call: call, side: side, sess: sess, ctx: ctx, lang: s.defaultLang, caller: caller, source: talker.source(), log: log}
	if isExt {
		if ext, err := s.st.GetExtensionByNumber(ctx, caller.Number); err == nil {
			as.ext = &ext
			as.lang = prompts.Lang(ext.Language)
		}
	}
	s.bus.Publish(events.CallAnswered, call.Info())
	connected := as.run(d)
	sess.Close()
	call.mu.Lock()
	call.local = ""
	filled := *call.slot(side) != nil
	call.mu.Unlock()
	if !connected || !filled {
		call.relay.DetachLocal(side)
		if ctx.Err() == nil {
			call.Hangup("local-done")
		}
	}
}

// run works through targets until connected (true) or done.
func (as *appSession) run(d dest) bool {
	for hops := 0; hops < 30; hops++ {
		if as.ctx.Err() != nil {
			return false
		}
		as.call.mu.Lock()
		as.call.local = d.kind
		as.call.mu.Unlock()
		var next *dest
		switch d.kind {
		case destIVR:
			next = as.runIVR(d)
		case destQueue:
			n, connected := as.runQueue(*d.queue)
			if connected {
				return true
			}
			next = n
		case destVoicemail:
			as.runVoicemail(*d.mailbox)
		case destFeature:
			as.runFeature(d.feature, d.arg)
		case destPark:
			n, connected := as.runPark(d)
			if connected {
				return true
			}
			next = n
		case destMessage:
			as.say(as.sys(d.arg), media.Silence(500*time.Millisecond))
		case destConference:
			as.runConference(*d.conf)
		default:
			n, connected := as.connect(d, as.ringback())
			if connected {
				return true
			}
			next = n
		}
		if next == nil {
			return false
		}
		d = *next
	}
	as.log.Warn("too many redirects in prompts")
	return false
}

// connect lets a ringing target be called. Meanwhile the caller hears bg.
func (as *appSession) connect(d dest, bg media.Source) (*dest, bool) {
	as.sess.SetBackground(bg)
	ctx, cancel := context.WithTimeout(as.ctx, maxRingTime)
	defer cancel()
	out, ok := as.s.connectWith(ctx, as.call, as.side, as.caller, as.log, func(ctx context.Context, r *ringer) outcome {
		return as.s.ringDest(ctx, r, d, 0)
	})
	if ok {
		return nil, true
	}
	as.sess.SetBackground(nil)
	if out.local != nil {
		return out.local, false
	}
	if as.ctx.Err() == nil {
		key := "queue_unavailable"
		if out.code == 404 {
			key = "not_found"
		}
		as.say(as.sys(key), as.sys("goodbye"))
	}
	return nil, false
}

// ringback is the ringing tone (425 Hz, 1 s on, 4 s off).
func (as *appSession) ringback() media.Source {
	return media.Loop(media.Concat(media.Tone(425, time.Second, 0.15), media.Silence(4*time.Second)))
}

// --- prompts ---

func (as *appSession) sys(key string) media.Audio { return prompts.System(as.lang, key) }

// prompt loads a custom prompt in the caller's language (otherwise in the
// other language, otherwise the system prompt key).
func (as *appSession) prompt(id *int64, key string) media.Audio {
	if a := as.s.promptAudio(as.ctx, id, as.lang); a != nil {
		return a
	}
	if key == "" {
		return nil
	}
	return as.sys(key)
}

func (s *Server) promptAudio(ctx context.Context, id *int64, lang string) media.Audio {
	if id == nil || *id == 0 {
		return nil
	}
	for _, l := range []string{lang, "de", "en"} {
		if wav, err := s.st.PromptAudio(ctx, *id, l); err == nil {
			if a, err := media.Decode(wav); err == nil {
				return a
			}
		}
	}
	return nil
}

// say plays prompts without interruption.
func (as *appSession) say(parts ...media.Audio) bool {
	_, err := as.sess.PlayAll(as.ctx, false, parts...)
	return err == nil
}

// ask plays prompts that a key may interrupt, and then waits
// timeout for a key.
func (as *appSession) ask(timeout time.Duration, parts ...media.Audio) (rune, error) {
	d, err := as.sess.PlayAll(as.ctx, true, parts...)
	if d != 0 || err != nil {
		return d, err
	}
	return as.sess.ReadDigit(as.ctx, timeout)
}

// --- music ---

var (
	defaultMusicOnce sync.Once
	defaultMusic     media.Audio
)

func builtinMusic() media.Audio {
	defaultMusicOnce.Do(func() { defaultMusic = media.DefaultMusic() })
	return defaultMusic
}

// musicSource returns hold music from a playlist (nil/empty = built-in music).
func (s *Server) musicSource(ctx context.Context, playlistID *int64, lang string) media.Source {
	if playlistID == nil || *playlistID == 0 {
		if v, _ := s.st.GetSetting(ctx, "media.hold_playlist_id", ""); v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil {
				playlistID = &id
			}
		}
	}
	if playlistID != nil && *playlistID != 0 {
		if p, err := s.st.GetPlaylist(ctx, *playlistID); err == nil {
			files, _ := s.st.PlaylistAudio(ctx, p.ID)
			pl := media.Playlist{Shuffle: p.Shuffle, Every: time.Duration(p.InterjectSeconds) * time.Second}
			for _, f := range files {
				if a, err := media.Decode(f); err == nil && len(a) > 0 {
					pl.Tracks = append(pl.Tracks, a)
				}
			}
			pl.Interject = s.promptAudio(ctx, p.InterjectPromptID, lang)
			if len(pl.Tracks) == 0 {
				pl.Tracks = []media.Audio{builtinMusic()}
			}
			return pl.Source()
		}
	}
	return media.Loop(builtinMusic())
}

// --- hold with music ---

// applyHold applies the most recently requested hold state of a side.
func (s *Server) applyHold(call *Call, side string) {
	call.holdMu.Lock()
	defer call.holdMu.Unlock()
	call.mu.Lock()
	want := call.holdWant[side]
	call.mu.Unlock()
	if want {
		s.startHold(call, side)
	} else {
		s.stopHold(call, side)
	}
}

// startHold: side has put the call on hold; the other party hears hold music.
func (s *Server) startHold(call *Call, side string) {
	call.mu.Lock()
	if call.ended || call.local != "" || call.moh[side] != nil || *call.slot(call.other(side)) == nil {
		call.mu.Unlock()
		return
	}
	call.mu.Unlock()
	sess := s.sessionFor(call, side)
	if sess == nil {
		return
	}
	sess.SetBackground(s.musicSource(call.ctx, nil, s.defaultLang))
	call.mu.Lock()
	if call.moh[side] != nil || call.ended {
		call.mu.Unlock()
		sess.Close()
		return
	}
	call.moh[side] = sess
	call.mu.Unlock()
	s.log.Debug("hold music on", "call", call.ID, "side", side)
}

// stopHold ends the hold music on side.
func (s *Server) stopHold(call *Call, side string) {
	call.mu.Lock()
	sess := call.moh[side]
	delete(call.moh, side)
	call.mu.Unlock()
	if sess != nil {
		call.relay.DetachLocal(side)
		sess.Close()
		s.log.Debug("hold music off", "call", call.ID, "side", side)
	}
}

// --- feature codes ---

// runFeature serves a feature code (see store.DefaultFeatureCodes).
func (as *appSession) runFeature(feature, arg string) {
	switch feature {
	case store.FeatVoicemail:
		as.checkVoicemail(arg)
	case store.FeatRecordPrompt:
		as.recordPrompt(arg)
	case store.FeatAgentLogin, store.FeatAgentLogout, store.FeatAgentPause:
		as.agentCode(feature)
	case store.FeatForwardAlways, store.FeatForwardNoAnswer, store.FeatForwardBusy:
		as.setForward(feature, arg)
	case store.FeatDND, store.FeatHideNumberToggle:
		as.toggle(feature)
	case store.FeatBlockLastCaller:
		as.blockLastCaller()
	default:
		as.say(as.sys("not_found"))
	}
}
