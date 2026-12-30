package sip

// Call recording: a call is recorded automatically after the notice, the
// in-call code pauses the recording, and the stereo WAV holds the caller's
// audio on the left channel only while recording was active.

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"capypbx/internal/media"
	"capypbx/internal/store"
)

func TestCallRecording(t *testing.T) {
	p := startPBX(t, 25960)
	ctx := context.Background()
	dir := t.TempDir()
	p.srv.SetRecordingDir(dir)
	if err := p.st.SetRecordingSettings(ctx, store.RecordingSettings{Mode: store.RecordModeAll, OnDemand: true, Notice: true, RetentionDays: 30}); err != nil {
		t.Fatal(err)
	}
	a := newPhone(t, "101", p.addr, 25971)
	b := newPhone(t, "102", p.addr, 25972)
	for _, ph := range []*phone{a, b} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v", ph.number, err)
		}
	}
	oc := a.dial(t, "102")
	d := b.expectRing(t, 3*time.Second)
	go func() { _ = d.RespondSDP(b.sdp("9")) }()
	oc.answered(t)
	ma := newMediaPeer(t, a, oc.d.InviteResponse.Body())
	mb := newMediaPeer(t, b, d.InviteRequest.Body())

	// both hear the notice, then the call is recorded
	waitFor(t, 8*time.Second, "notice to both parties", func() bool { return ma.loud.Load() > 20 && mb.loud.Load() > 20 })
	waitFor(t, 8*time.Second, "recording active", func() bool { return onlyCall(t, p).Recording })

	ma.speak(media.Tone(440, time.Second, 0.3))
	// *1 pauses
	ma.key('*')
	ma.key('1')
	waitFor(t, 3*time.Second, "recording paused", func() bool { return !onlyCall(t, p).Recording })
	time.Sleep(600 * time.Millisecond) // beep
	ma.speak(media.Tone(440, 800*time.Millisecond, 0.3))
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)

	recs, _ := p.st.FindCallRecords(ctx, store.CallFilter{Recorded: true, Limit: 5})
	if len(recs) != 1 || !recs[0].Recorded {
		t.Fatalf("call records with recording: %+v", recs)
	}
	path, ok := p.srv.RecordingPath(recs[0].Recording)
	if !ok {
		t.Fatalf("recording path %q", recs[0].Recording)
	}
	wav, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(wav) < 44 || string(wav[:4]) != "RIFF" || binary.LittleEndian.Uint16(wav[22:]) != 2 || binary.LittleEndian.Uint32(wav[24:]) != media.Rate {
		t.Fatalf("not a 16 kHz stereo wav (%d bytes)", len(wav))
	}
	// count loud 20 ms blocks per channel
	data := wav[44:]
	frames := len(data) / 4
	var loud [2]int
	for blk := 0; blk+media.FrameSamples <= frames; blk += media.FrameSamples {
		var sum [2]int64
		for i := blk; i < blk+media.FrameSamples; i++ {
			for ch := 0; ch < 2; ch++ {
				v := int64(int16(binary.LittleEndian.Uint16(data[4*i+2*ch:])))
				if v < 0 {
					v = -v
				}
				sum[ch] += v
			}
		}
		for ch := 0; ch < 2; ch++ {
			if sum[ch]/media.FrameSamples > 300 {
				loud[ch]++
			}
		}
	}
	// 1 s of tone = 50 blocks; the paused tone must not be in the file
	if loud[0] < 40 || loud[0] > 60 || loud[1] > 2 {
		t.Fatalf("loud blocks left/right = %d/%d", loud[0], loud[1])
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.Base(path)+".l.tmp")); !os.IsNotExist(err) {
		t.Fatal("temporary file left behind")
	}

	// retention: an old recording is deleted with its file
	if _, err := p.st.DB.Exec(`UPDATE call_records SET started_at = ?`, time.Now().AddDate(0, 0, -40)); err != nil {
		t.Fatal(err)
	}
	p.srv.PurgeRecordings(ctx)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired recording still there")
	}
	if recs, _ := p.st.FindCallRecords(ctx, store.CallFilter{Recorded: true, Limit: 5}); len(recs) != 0 {
		t.Fatalf("expired recording still listed: %+v", recs)
	}
}

func TestRecordingDecision(t *testing.T) {
	p := startPBX(t, 26060)
	ctx := context.Background()
	call := &Call{Direction: "internal", From: Party{Number: "101"}, To: Party{Number: "102"}, fromExt: true, toExt: true}
	set := store.RecordingSettings{Mode: store.RecordModeExternal}
	if p.srv.recordingDecision(ctx, call, set) {
		t.Fatal("internal call recorded in external mode")
	}
	e := extension(t, p, "101")
	e.Record = store.RecordAlways
	if err := p.st.UpdateExtension(ctx, &e); err != nil {
		t.Fatal(err)
	}
	if !p.srv.recordingDecision(ctx, call, set) {
		t.Fatal("extension with always not recorded")
	}
	e2 := extension(t, p, "102")
	e2.Record = store.RecordNever
	if err := p.st.UpdateExtension(ctx, &e2); err != nil {
		t.Fatal(err)
	}
	set.Mode = store.RecordModeAll
	if p.srv.recordingDecision(ctx, call, set) {
		t.Fatal("never must win")
	}
	if f, _, ok := store.MatchFeatureCode(p.srv.featureCodes(), "*1"); ok {
		t.Fatalf("in-call code matched as dial code: %s", f)
	}
}
