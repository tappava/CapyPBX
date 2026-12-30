package sip

// Call parking: a blind transfer to 70 parks the other party on 71, a BLF
// key on 71 lights up, another phone takes the call by dialing 71, and a call
// nobody takes rings back at the person who parked it.

import (
	"context"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/store"
)

func transferTo(t *testing.T, d *sipgo.DialogServerSession, target string) {
	t.Helper()
	refer := sip.NewRequest(sip.REFER, *d.InviteRequest.Contact().Address.Clone())
	refer.AppendHeader(sip.NewHeader("Refer-To", "<sip:"+target+"@127.0.0.1>"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := d.Do(ctx, refer)
	if err != nil || res.StatusCode != 202 {
		t.Fatalf("refer to %s: %v %v", target, err, res)
	}
}

func waitParked(t *testing.T, p *pbx, n int) []ParkedCall {
	t.Helper()
	var list []ParkedCall
	waitFor(t, 5*time.Second, "parked calls", func() bool {
		list = p.srv.ParkedCalls()
		return len(list) == n
	})
	return list
}

func TestCallParking(t *testing.T) {
	p := startPBX(t, 25860)
	ctx := context.Background()
	ext := store.Extension{Number: "103", Name: "Cem", Language: "de", SIPPasswordEnc: "-", SIPHA1: HA1("103", testRealm, "pw103"), Enabled: true, Codecs: []string{CodecG722, CodecPCMA}}
	if err := p.st.CreateExtension(ctx, &ext); err != nil {
		t.Fatal(err)
	}
	ps := store.DefaultParkSettings
	ps.TimeoutSeconds = 3
	if err := p.st.SetParkSettings(ctx, ps); err != nil {
		t.Fatal(err)
	}
	if owner, _ := p.st.NumberOwner(ctx, "75"); owner == "" {
		t.Fatal("slot 75 is not reserved for parking")
	}
	a := newPhone(t, "101", p.addr, 25871)
	b := newPhone(t, "102", p.addr, 25872)
	c := newPhone(t, "103", p.addr, 25873)
	for _, ph := range []*phone{a, b, c} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v", ph.number, err)
		}
	}
	c.subscribe(t, "71", "dialog")
	c.expectNotify(t, "dialog", "<dialog-info")

	// 101 calls 102, 102 parks the call
	oc := a.dial(t, "102")
	d := b.expectRing(t, 3*time.Second)
	<-answer(b, d)
	oc.answered(t)
	transferTo(t, d, "70")
	list := waitParked(t, p, 1)
	if list[0].Slot != "71" || list[0].ParkedBy != "102" || list[0].Caller.Number != "101" {
		t.Fatalf("parked: %+v", list)
	}
	c.expectNotify(t, "dialog", "confirmed")
	ended(t, d.Context(), "102 after parking")
	if ci := onlyCall(t, p); ci.Local != "park" {
		t.Fatalf("call while parked: %+v", ci)
	}

	// an empty slot cannot be taken
	empty := c.dial(t, "72")
	select {
	case err := <-empty.err:
		if err == nil {
			t.Fatal("empty slot answered")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("empty slot: no answer")
	}

	// 103 takes the call from 71
	take := c.dial(t, "71")
	take.answered(t)
	waitParked(t, p, 0)
	waitFor(t, 3*time.Second, "101 and 103 connected", func() bool {
		cs := p.srv.ActiveCalls()
		return len(cs) == 1 && cs[0].Local == "" && cs[0].From.Number == "101" && cs[0].To.Number == "103"
	})
	c.expectNotify(t, "dialog", "!<dialog ")

	// 103 parks it on 74; nobody takes it, so it rings back at 103
	d3 := take.d
	refer := sip.NewRequest(sip.REFER, *d3.InviteResponse.Contact().Address.Clone())
	refer.AppendHeader(sip.NewHeader("Refer-To", "<sip:74@127.0.0.1>"))
	rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	res, err := d3.Do(rctx, refer)
	cancel()
	if err != nil || res.StatusCode != 202 {
		t.Fatalf("refer: %v %v", err, res)
	}
	if list := waitParked(t, p, 1); list[0].Slot != "74" || list[0].ParkedBy != "103" {
		t.Fatalf("parked on 74: %+v", list)
	}
	_ = d3.Bye(ctx)
	back := c.expectRing(t, 8*time.Second)
	<-answer(c, back)
	waitParked(t, p, 0)
	waitFor(t, 3*time.Second, "connected again", func() bool {
		cs := p.srv.ActiveCalls()
		return len(cs) == 1 && cs[0].Local == "" && cs[0].To.Number == "103"
	})
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)
}
