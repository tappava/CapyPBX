package sip

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	pionrtp "github.com/pion/rtp"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
)

// Call recording: the RTP relay hands every relayed packet to a tap that
// decodes both directions into a stereo WAV file (side A = left, side B =
// right). Recording starts automatically (global mode, per-extension
// choice) or on demand with the in-call feature code, which also pauses and
// resumes it.

// SetRecordingDir sets where recordings are stored ("" = recording off).
func (s *Server) SetRecordingDir(dir string) { s.recDir = dir }

// RecordingDir returns the recordings directory.
func (s *Server) RecordingDir() string { return s.recDir }

// callRecording is the recording state of one call.
type callRecording struct {
	mu      sync.Mutex
	rec     *media.Recorder
	rel     string // file path relative to the recordings directory
	busy    bool   // a notice is playing
	dtmf    [2]digitState
	code    string // in-call toggle code ("" = off)
	extSide [2]bool
	dtmfPT  [2]int
}

// active reports whether the call is being recorded (not paused).
func (cr *callRecording) active() bool {
	cr.mu.Lock()
	rec := cr.rec
	cr.mu.Unlock()
	return rec != nil && !rec.Paused()
}

// digitState collects RFC 4733 key presses of one direction.
type digitState struct {
	have   bool
	lastTS uint32
	keys   string
	at     time.Time
}

// recordingDecision says whether a call is recorded automatically.
func (s *Server) recordingDecision(ctx context.Context, call *Call, set store.RecordingSettings) bool {
	call.mu.Lock()
	dir := call.Direction
	parties := []struct {
		p     Party
		isExt bool
	}{{call.From, call.fromExt}, {call.To, call.toExt}}
	trunk := call.trunk != nil
	call.mu.Unlock()
	always := false
	for _, x := range parties {
		if !x.isExt {
			continue
		}
		e, err := s.st.GetExtensionByNumber(ctx, x.p.Number)
		if err != nil {
			continue
		}
		switch e.Record {
		case store.RecordNever:
			return false // privacy wins
		case store.RecordAlways:
			always = true
		}
	}
	if always {
		return true
	}
	switch set.Mode {
	case store.RecordModeAll:
		return true
	case store.RecordModeExternal:
		return dir != "internal" || trunk
	}
	return false
}

// autoRecord prepares recording for an answered call: it starts the
// recording if the settings ask for it and installs the in-call code.
// It is called again after every transfer and is idempotent.
func (s *Server) autoRecord(call *Call) {
	if s.recDir == "" {
		return
	}
	ctx := call.ctx
	set, err := s.st.RecordingSettings(ctx)
	if err != nil {
		return
	}
	call.mu.Lock()
	cr := call.recording
	codec := call.Codec
	ended := call.ended
	call.mu.Unlock()
	if ended {
		return
	}
	if !media.Supported(codec) {
		if set.Mode != store.RecordModeOff {
			s.log.Info("recording skipped (codec)", "call", call.ID, "codec", codec)
		}
		return
	}
	code := ""
	if set.OnDemand {
		code = s.featureCode(store.FeatRecordToggle)
	}
	want := s.recordingDecision(ctx, call, set)
	if cr == nil {
		if !want && code == "" {
			return
		}
		cr = &callRecording{}
		call.mu.Lock()
		if call.recording != nil {
			cr = call.recording
		} else {
			call.recording = cr
		}
		call.mu.Unlock()
	}
	s.updateTap(call, cr, code)
	cr.mu.Lock()
	running := cr.rec != nil
	cr.mu.Unlock()
	if want && !running {
		s.startRecording(call, cr, set.Notice)
	}
}

// updateTap refreshes the per-direction info (which side is an extension,
// key payload type) and installs the tap on the relay.
func (s *Server) updateTap(call *Call, cr *callRecording, code string) {
	call.mu.Lock()
	ext := [2]bool{call.fromExt, call.toExt}
	codec := call.Codec
	legs := [2]*leg{call.legA, call.legB}
	call.mu.Unlock()
	var pts [2]int
	for i, l := range legs {
		pts[i] = -1
		if l == nil {
			continue
		}
		l.mu.Lock()
		sd := l.sdp
		l.mu.Unlock()
		if sd != nil {
			_, pts[i] = payloadTypes(sd, codec)
		}
	}
	cr.mu.Lock()
	cr.code, cr.extSide, cr.dtmfPT = code, ext, pts
	cr.mu.Unlock()
	call.relay.SetTap(func(aToB bool, pkt []byte) { s.tapPacket(call, cr, aToB, pkt) })
}

// tapPacket sees every relayed RTP packet of the call.
func (s *Server) tapPacket(call *Call, cr *callRecording, aToB bool, pkt []byte) {
	ch := 1
	if aToB {
		ch = 0
	}
	cr.mu.Lock()
	rec := cr.rec
	toggle := false
	if cr.code != "" && cr.extSide[ch] && len(pkt) >= 16 {
		toggle = cr.dtmf[ch].feed(pkt, cr.dtmfPT[ch], cr.code)
	}
	cr.mu.Unlock()
	if rec != nil {
		rec.Write(ch, pkt)
	}
	if toggle {
		go s.toggleRecording(call, cr)
	}
}

// feed evaluates a packet and reports whether the code was completed.
func (d *digitState) feed(pkt []byte, pt int, code string) bool {
	var h pionrtp.Header
	n, err := h.Unmarshal(pkt)
	if err != nil || len(pkt)-n < 4 {
		return false
	}
	if pt >= 0 && int(h.PayloadType) != pt {
		return false
	}
	if pt < 0 && (h.PayloadType < 96 || len(pkt)-n != 4) {
		return false
	}
	if d.have && h.Timestamp == d.lastTS {
		return false // same key press
	}
	d.have, d.lastTS = true, h.Timestamp
	ev := pkt[n]
	var k byte
	switch {
	case ev <= 9:
		k = '0' + ev
	case ev == 10:
		k = '*'
	case ev == 11:
		k = '#'
	default:
		return false
	}
	if time.Since(d.at) > 3*time.Second {
		d.keys = ""
	}
	d.at = time.Now()
	d.keys += string(k)
	if len(d.keys) > len(code) {
		d.keys = d.keys[len(d.keys)-len(code):]
	}
	if d.keys == code {
		d.keys = ""
		return true
	}
	return false
}

// startRecording opens the file and plays the notice.
func (s *Server) startRecording(call *Call, cr *callRecording, notice bool) bool {
	cr.mu.Lock()
	if cr.rec != nil || cr.busy {
		cr.mu.Unlock()
		return false
	}
	cr.busy = true
	cr.mu.Unlock()
	defer func() {
		cr.mu.Lock()
		cr.busy = false
		cr.mu.Unlock()
	}()
	if notice {
		s.announce(call, "rec_notice")
	}
	rel := filepath.Join(call.StartedAt.Format("2006"), call.StartedAt.Format("01"), safeName(call.ID)+".wav")
	rec, err := media.NewRecorder(filepath.Join(s.recDir, rel))
	if err != nil {
		s.log.Error("start recording", "call", call.ID, "err", err)
		return false
	}
	call.mu.Lock()
	ended := call.ended
	call.mu.Unlock()
	if ended {
		rec.Abort()
		return false
	}
	cr.mu.Lock()
	cr.rec, cr.rel = rec, rel
	cr.mu.Unlock()
	s.log.Info("recording started", "call", call.ID)
	s.bus.Publish(events.CallRecording, map[string]any{"call_id": call.ID, "recording": true})
	return true
}

// toggleRecording: the in-call code was keyed.
func (s *Server) toggleRecording(call *Call, cr *callRecording) {
	cr.mu.Lock()
	rec, busy := cr.rec, cr.busy
	cr.mu.Unlock()
	if busy {
		return
	}
	if rec == nil {
		set, _ := s.st.RecordingSettings(call.ctx)
		s.startRecording(call, cr, set.Notice)
		return
	}
	paused := !rec.Paused()
	rec.SetPaused(paused)
	s.log.Info("recording toggled", "call", call.ID, "paused", paused)
	s.bus.Publish(events.CallRecording, map[string]any{"call_id": call.ID, "recording": !paused})
	cr.mu.Lock()
	cr.busy = true
	cr.mu.Unlock()
	s.announceAudio(call, func(string) media.Audio { return media.Beep() })
	cr.mu.Lock()
	cr.busy = false
	cr.mu.Unlock()
}

// finishRecording closes the file when the call ends; it returns the
// relative path ("" = none).
func (s *Server) finishRecording(call *Call) string {
	call.mu.Lock()
	cr := call.recording
	call.mu.Unlock()
	if cr == nil {
		return ""
	}
	call.relay.SetTap(nil)
	cr.mu.Lock()
	rec, rel := cr.rec, cr.rel
	cr.rec = nil
	cr.mu.Unlock()
	if rec == nil {
		return ""
	}
	d, err := rec.Close()
	if err != nil {
		if err != media.ErrEmptyRecording {
			s.log.Error("write recording", "call", call.ID, "err", err)
		}
		return ""
	}
	s.log.Info("recording saved", "call", call.ID, "file", rel, "duration", d.Round(time.Second))
	return filepath.ToSlash(rel)
}

// announce plays a system prompt to both parties of a running call.
func (s *Server) announce(call *Call, key string) {
	s.announceAudio(call, func(lang string) media.Audio { return prompts.System(lang, key) })
}

// announceAudio plays audio to both parties; meanwhile they do not hear
// each other. Nothing happens while the PBX serves a side (hold music,
// prompts).
func (s *Server) announceAudio(call *Call, audio func(lang string) media.Audio) {
	call.mu.Lock()
	ok := !call.ended && call.local == "" && len(call.moh) == 0 && call.legA != nil && call.legB != nil
	parties := [2]Party{call.From, call.To}
	ext := [2]bool{call.fromExt, call.toExt}
	call.mu.Unlock()
	if !ok {
		return
	}
	// the session on side "b" talks to party A and vice versa
	var wg sync.WaitGroup
	sessions := map[string]*media.Session{}
	for i, side := range []string{"b", "a"} {
		lang := s.defaultLang
		if ext[i] {
			if e, err := s.st.GetExtensionByNumber(call.ctx, parties[i].Number); err == nil {
				lang = prompts.Lang(e.Language)
			}
		}
		sess := s.sessionFor(call, side)
		if sess == nil {
			continue
		}
		sessions[side] = sess
		a := audio(lang)
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(call.ctx, a.Duration()+2*time.Second)
			defer cancel()
			_, _ = sess.PlayAll(ctx, false, a)
		}()
	}
	wg.Wait()
	for side, sess := range sessions {
		call.relay.DetachLocal(side)
		sess.Close()
	}
}

// safeName keeps a file name to letters, digits, - and _.
func safeName(id string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '_'
	}, id)
}

// RecordingPath resolves a stored recording path below the recordings directory.
func (s *Server) RecordingPath(rel string) (string, bool) {
	if s.recDir == "" || rel == "" {
		return "", false
	}
	p := filepath.Join(s.recDir, filepath.FromSlash(rel))
	if !strings.HasPrefix(p, filepath.Clean(s.recDir)+string(filepath.Separator)) {
		return "", false
	}
	return p, true
}

// PurgeRecordings deletes recordings older than the retention period.
func (s *Server) PurgeRecordings(ctx context.Context) {
	set, err := s.st.RecordingSettings(ctx)
	if err != nil || set.RetentionDays <= 0 {
		return
	}
	old, err := s.st.ExpiredRecordings(ctx, time.Now().AddDate(0, 0, -set.RetentionDays))
	if err != nil {
		s.log.Error("list expired recordings", "err", err)
		return
	}
	for _, r := range old {
		if p, ok := s.RecordingPath(r.Path); ok {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				s.log.Warn("delete recording", "file", r.Path, "err", err)
				continue
			}
		}
		_ = s.st.ClearCallRecording(ctx, r.CallRecordID)
	}
	if len(old) > 0 {
		s.log.Info("old recordings deleted", "count", len(old))
	}
}
