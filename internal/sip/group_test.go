package sip

// Integration test stage 3: ring group, ring chain with "keeps ringing",
// forwarding on no answer, call pickup, blind transfer and
// attended transfer.

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/store"
)

type outCall struct {
	d   *sipgo.DialogClientSession
	err chan error
}

func (p *phone) dial(t *testing.T, number string) outCall {
	t.Helper()
	inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: number, Host: "127.0.0.1", Port: mustPort(p.pbx)})
	inv.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: testRealm}, Params: tagParams("tag", newID())})
	inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	inv.SetBody(p.sdp("9 8"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	d, err := p.dcli.WriteInvite(ctx, inv)
	if err != nil {
		t.Fatal(err)
	}
	oc := outCall{d: d, err: make(chan error, 1)}
	go func() {
		err := d.WaitAnswer(ctx, sipgo.AnswerOptions{Username: p.number, Password: "pw" + p.number})
		if err == nil {
			err = d.Ack(ctx)
		}
		oc.err <- err
	}()
	return oc
}

func (oc outCall) answered(t *testing.T) {
	t.Helper()
	select {
	case err := <-oc.err:
		if err != nil {
			t.Fatalf("call: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("call was not answered")
	}
}

func (p *phone) expectRing(t *testing.T, within time.Duration) *sipgo.DialogServerSession {
	t.Helper()
	select {
	case d := <-p.ringCh:
		return d
	case <-time.After(within):
		t.Fatalf("%s is not ringing", p.number)
	}
	return nil
}

func (p *phone) expectNoRing(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case <-p.ringCh:
		t.Fatalf("%s is ringing but should not", p.number)
	case <-time.After(within):
	}
}

func answer(p *phone, d *sipgo.DialogServerSession) chan struct{} {
	done := make(chan struct{})
	go func() { _ = d.RespondSDP(p.sdp("8")); close(done) }()
	return done
}

func ended(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: dialog not ended", what)
	}
}

func onlyCall(t *testing.T, p *pbx) CallInfo {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		calls := p.srv.ActiveCalls()
		if len(calls) == 1 && calls[0].State == "answered" {
			return calls[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("active calls: %+v", calls)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitNoCalls(t *testing.T, p *pbx) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(p.srv.ActiveCalls()) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("calls still active: %+v", p.srv.ActiveCalls())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestGroupsChainsTransfer(t *testing.T) {
	p := startPBX(t, 25260)
	ctx := context.Background()
	ext := store.Extension{Number: "103", Name: "Clara", Language: "de", SIPPasswordEnc: "-", SIPHA1: HA1("103", testRealm, "pw103"), Enabled: true, Codecs: []string{CodecG722, CodecPCMA}}
	if err := p.st.CreateExtension(ctx, &ext); err != nil {
		t.Fatal(err)
	}
	ph := map[string]*phone{}
	for i, n := range []string{"101", "102", "103"} {
		ph[n] = newPhone(t, n, p.addr, 25271+i)
		if res, err := ph[n].register("pw" + n); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v %v", n, err, res)
		}
	}
	a, b, c := ph["101"], ph["102"], ph["103"]

	// --- 1. ring group 600: 102 and 103 ring at the same time, 103 answers ---
	g := store.Group{Name: "Vertrieb", Number: "600", Strategy: store.StrategySimultaneous, RingSeconds: 20, Members: []string{"102", "103"}}
	if err := p.st.SaveGroup(ctx, &g); err != nil {
		t.Fatal(err)
	}
	oc := a.dial(t, "600")
	d2 := b.expectRing(t, 3*time.Second)
	d3 := c.expectRing(t, 3*time.Second)
	answer(c, d3)
	oc.answered(t)
	ended(t, d2.Context(), "102 after 103 answered")
	if ci := onlyCall(t, p); ci.To.Number != "103" || ci.Via != "Vertrieb" {
		t.Fatalf("group call: %+v", ci)
	}
	_ = oc.d.Bye(ctx)
	ended(t, d3.Context(), "103 bye")
	waitNoCalls(t, p)

	// --- 2. chain 700: first 102, after 1 s also 103 (102 keeps ringing), 102 answers ---
	ch := store.Chain{Name: "Zentrale", Number: "700", Steps: []store.ChainStep{
		{TargetType: "extension", Target: "102", Seconds: 1},
		{TargetType: "group", Target: strconv.FormatInt(g.ID, 10), Seconds: 10, ContinueRinging: true},
	}}
	if err := p.st.SaveChain(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	oc = a.dial(t, "700")
	d2 = b.expectRing(t, 3*time.Second)
	start := time.Now()
	d3 = c.expectRing(t, 3*time.Second)
	if time.Since(start) < 700*time.Millisecond {
		t.Fatal("step 2 came too early")
	}
	select {
	case <-d2.Context().Done():
		t.Fatal("102 should keep ringing")
	default:
	}
	answer(b, d2)
	oc.answered(t)
	ended(t, d3.Context(), "103 after 102 answered")
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)

	// --- 3. forwarding from 102 to 103 after 1 s without answer ---
	e2, _ := p.st.GetExtensionByNumber(ctx, "102")
	e2.Forward = store.Forwarding{NoAnswer: "103", NoAnswerSeconds: 1}
	if err := p.st.UpdateExtension(ctx, &e2); err != nil {
		t.Fatal(err)
	}
	oc = a.dial(t, "102")
	d2 = b.expectRing(t, 3*time.Second)
	d3 = c.expectRing(t, 4*time.Second)
	ended(t, d2.Context(), "102 after forwarding")
	answer(c, d3)
	oc.answered(t)
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)
	e2.Forward = store.Forwarding{}
	_ = p.st.UpdateExtension(ctx, &e2)

	// --- 4. pickup: 101 calls 102, 103 picks up with **102 ---
	oc = a.dial(t, "102")
	d2 = b.expectRing(t, 3*time.Second)
	pick := c.dial(t, "**102")
	pick.answered(t)
	oc.answered(t)
	ended(t, d2.Context(), "102 after pickup")
	if ci := onlyCall(t, p); ci.To.Number != "103" {
		t.Fatalf("pickup: %+v", ci)
	}
	_ = oc.d.Bye(ctx)
	ended(t, pick.d.Context(), "103 after bye")
	waitNoCalls(t, p)

	// --- 5. blind transfer: 101 ↔ 102, 102 transfers to 103 ---
	oc = a.dial(t, "102")
	d2 = b.expectRing(t, 3*time.Second)
	acked := answer(b, d2)
	oc.answered(t)
	<-acked
	refer := sip.NewRequest(sip.REFER, *d2.InviteRequest.Contact().Address.Clone())
	refer.AppendHeader(sip.NewHeader("Refer-To", "<sip:103@127.0.0.1>"))
	rctx, rcancel := context.WithTimeout(ctx, 3*time.Second)
	res, err := d2.Do(rctx, refer)
	rcancel()
	if err != nil || res.StatusCode != 202 {
		t.Fatalf("refer: %v %v", err, res)
	}
	d3 = c.expectRing(t, 3*time.Second)
	if f := d3.InviteRequest.From(); f.Address.User != "101" {
		t.Fatalf("display at the target: %v", f)
	}
	acked3 := answer(c, d3)
	ended(t, d2.Context(), "102 after transfer")
	<-acked3
	ci := onlyCall(t, p)
	if ci.From.Number != "101" || ci.To.Number != "103" {
		t.Fatalf("after blind transfer: %+v", ci)
	}

	// --- 6. attended: 103 (in a call with 101) calls 102 and then transfers ---
	cons := c.dial(t, "102")
	d2 = b.expectRing(t, 3*time.Second)
	answer(b, d2)
	cons.answered(t)
	replaces := fmt.Sprintf("%s;to-tag=%s;from-tag=%s", cons.d.InviteRequest.CallID().Value(), "x", "y")
	refer = sip.NewRequest(sip.REFER, *d3.InviteRequest.Contact().Address.Clone())
	refer.AppendHeader(sip.NewHeader("Refer-To", "<sip:102@127.0.0.1?Replaces="+urlEscape(replaces)+">"))
	rctx, rcancel = context.WithTimeout(ctx, 3*time.Second)
	res, err = d3.Do(rctx, refer)
	rcancel()
	if err != nil || res.StatusCode != 202 {
		t.Fatalf("refer with replaces: %v %v", err, res)
	}
	select {
	case <-b.reinv:
	case <-time.After(3 * time.Second):
		t.Fatal("102 gets no re-invite")
	}
	ended(t, cons.d.Context(), "consultation 103-102")
	ended(t, d3.Context(), "103 in the first call")
	ci = onlyCall(t, p)
	if ci.From.Number != "101" || ci.To.Number != "102" {
		t.Fatalf("after attended transfer: %+v", ci)
	}
	_ = oc.d.Bye(ctx)
	ended(t, d2.Context(), "102 at the end")
	waitNoCalls(t, p)
	if p.srv.alloc.InUse() != 0 {
		t.Fatal("rtp ports not released")
	}
}

func urlEscape(s string) string {
	out := ""
	for _, r := range s {
		switch r {
		case ';':
			out += "%3B"
		case '=':
			out += "%3D"
		case '@':
			out += "%40"
		default:
			out += string(r)
		}
	}
	return out
}
