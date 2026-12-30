package sip

// Conference rooms: two callers hear each other through the mixer, a muted
// participant is not heard, a kicked participant's call ends, and a room
// with a PIN lets in only callers who key it in.

import (
	"context"
	"testing"
	"time"

	"capypbx/internal/media"
	"capypbx/internal/store"
)

func TestConferenceRoom(t *testing.T) {
	p := startPBX(t, 26160)
	ctx := context.Background()
	ext := store.Extension{Number: "103", Name: "Cem", Language: "de", SIPPasswordEnc: "-", SIPHA1: HA1("103", testRealm, "pw103"), Enabled: true, Codecs: []string{CodecG722, CodecPCMA}}
	if err := p.st.CreateExtension(ctx, &ext); err != nil {
		t.Fatal(err)
	}
	open := store.ConferenceRoom{Number: "850", Name: "Team", MaxMembers: 5}
	locked := store.ConferenceRoom{Number: "851", Name: "Board", PIN: "1234", HostPIN: "9999", MaxMembers: 5}
	for _, r := range []*store.ConferenceRoom{&open, &locked} {
		if err := p.st.SaveConferenceRoom(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if owner, _ := p.st.NumberOwner(ctx, "850"); owner == "" {
		t.Fatal("room number not reserved")
	}
	a := newPhone(t, "101", p.addr, 26171)
	b := newPhone(t, "102", p.addr, 26172)
	c := newPhone(t, "103", p.addr, 26173)
	for _, ph := range []*phone{a, b, c} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v", ph.number, err)
		}
	}
	members := func(room int64, n int) []ConferenceMember {
		t.Helper()
		var list []ConferenceMember
		waitFor(t, 8*time.Second, "conference members", func() bool {
			list = p.srv.ConferenceMembers(room)
			return len(list) == n
		})
		return list
	}

	oa := a.dial(t, "850")
	oa.answered(t)
	ma := newMediaPeer(t, a, oa.d.InviteResponse.Body())
	members(open.ID, 1)
	ob := b.dial(t, "850")
	ob.answered(t)
	mb := newMediaPeer(t, b, ob.d.InviteResponse.Body())
	list := members(open.ID, 2)
	time.Sleep(3 * time.Second) // "you are the first participant" and the join tone

	// b hears a through the mixer
	before := mb.loud.Load()
	ma.speak(media.Tone(440, time.Second, 0.3))
	time.Sleep(200 * time.Millisecond)
	if got := mb.loud.Load() - before; got < 30 {
		t.Fatalf("b heard %d loud packets of a", got)
	}
	// a muted: b hears nothing
	var ida int64
	for _, m := range list {
		if m.Number == "101" {
			ida = m.ID
		}
	}
	if !p.srv.MuteConferenceMember(open.ID, ida, true) {
		t.Fatal("mute failed")
	}
	before = mb.loud.Load()
	ma.speak(media.Tone(440, time.Second, 0.3))
	time.Sleep(200 * time.Millisecond)
	if got := mb.loud.Load() - before; got > 3 {
		t.Fatalf("b heard %d loud packets of muted a", got)
	}
	if !p.srv.ConferenceMembers(open.ID)[0].Muted {
		t.Fatal("member not shown as muted")
	}

	// kick b: the call ends
	for _, m := range list {
		if m.Number == "102" && !p.srv.KickConferenceMember(open.ID, m.ID) {
			t.Fatal("kick failed")
		}
	}
	ended(t, ob.d.Context(), "kicked participant")
	members(open.ID, 1)

	// PIN room: the host PIN makes c a host
	oc := c.dial(t, "851")
	oc.answered(t)
	mc := newMediaPeer(t, c, oc.d.InviteResponse.Body())
	time.Sleep(500 * time.Millisecond)
	for _, k := range "9999#" {
		mc.key(k)
	}
	if l := members(locked.ID, 1); !l[0].Host {
		t.Fatalf("host flag: %+v", l)
	}
	_ = oa.d.Bye(ctx)
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)
	if n := len(p.srv.ConferenceCounts()); n != 0 {
		t.Fatalf("rooms still active: %d", n)
	}
}
