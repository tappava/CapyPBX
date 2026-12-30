package sip

// Feature codes (configurable), call forwarding, do not disturb, withheld
// number and the block list for inbound trunk calls.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

// featureCall dials a feature code, waits until the PBX has answered and
// hung up again.
func featureCall(t *testing.T, p *phone, code string) {
	t.Helper()
	oc := p.dial(t, code)
	oc.answered(t)
	newMediaPeer(t, p, oc.d.InviteResponse.Body())
	select {
	case <-oc.d.Context().Done():
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the PBX did not hang up", code)
	}
}

func extension(t *testing.T, p *pbx, number string) store.Extension {
	t.Helper()
	e, err := p.st.GetExtensionByNumber(context.Background(), number)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestFeatureCodes(t *testing.T) {
	p := startPBX(t, 25660)
	ctx := context.Background()
	ext := store.Extension{Number: "103", Name: "Cem", Language: "de", SIPPasswordEnc: "-", SIPHA1: HA1("103", testRealm, "pw103"), Enabled: true, Codecs: []string{CodecG722, CodecPCMA}}
	if err := p.st.CreateExtension(ctx, &ext); err != nil {
		t.Fatal(err)
	}
	changed := make(chan int64, 8)
	p.srv.SetExtensionChangedHook(func(_ context.Context, id int64) { changed <- id })

	// codes are configurable: forwarding moves from *21 to *55
	if _, err := p.st.SetFeatureCodes(ctx, []store.FeatureCode{{Feature: store.FeatForwardAlways, Code: "*55", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	p.srv.ReloadFeatureCodes(ctx)
	if _, err := p.st.SetFeatureCodes(ctx, []store.FeatureCode{{Feature: store.FeatDND, Code: "*5", Enabled: true}}); err == nil {
		t.Fatal("*5 overlaps *55 and must be rejected")
	}

	a := newPhone(t, "101", p.addr, 25671)
	b := newPhone(t, "102", p.addr, 25672)
	c := newPhone(t, "103", p.addr, 25673)
	for _, ph := range []*phone{a, b, c} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v", ph.number, err)
		}
	}

	// the old code is gone
	old := a.dial(t, "*21102")
	select {
	case err := <-old.err:
		if err == nil {
			t.Fatal("*21 still works")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("*21: no answer")
	}

	featureCall(t, a, "*55102")
	select {
	case <-changed:
	case <-time.After(3 * time.Second):
		t.Fatal("no change notification")
	}
	if e := extension(t, p, "101"); e.Forward.Always != "102" {
		t.Fatalf("forwarding: %+v", e.Forward)
	}
	// 103 calls 101 and reaches 102
	oc := c.dial(t, "101")
	d := b.expectRing(t, 5*time.Second)
	a.expectNoRing(t, 300*time.Millisecond)
	<-answer(b, d)
	oc.answered(t)
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)

	// the same target again turns it off
	featureCall(t, a, "*55102")
	if e := extension(t, p, "101"); e.Forward.Always != "" {
		t.Fatalf("forwarding still on: %+v", e.Forward)
	}
	// invalid target: nothing changes
	featureCall(t, a, "*55101")
	if e := extension(t, p, "101"); e.Forward.Always != "" {
		t.Fatalf("forwarding to itself: %+v", e.Forward)
	}
	featureCall(t, a, "*67103")
	if e := extension(t, p, "101"); e.Forward.Busy != "103" {
		t.Fatalf("busy forwarding: %+v", e.Forward)
	}
	featureCall(t, a, "*67")
	if e := extension(t, p, "101"); e.Forward.Busy != "" {
		t.Fatalf("busy forwarding still on: %+v", e.Forward)
	}

	// do not disturb toggles
	featureCall(t, a, "*76")
	if e := extension(t, p, "101"); !e.DND {
		t.Fatal("dnd not on")
	}
	if st := p.srv.Status("101", true).Status; st != StatusDND {
		t.Fatalf("status: %s", st)
	}
	featureCall(t, a, "*76")
	if e := extension(t, p, "101"); e.DND {
		t.Fatal("dnd still on")
	}

	// withheld number toggles
	featureCall(t, a, "*32")
	if e := extension(t, p, "101"); !e.HideNumber {
		t.Fatal("hide number not on")
	}
	featureCall(t, a, "*32")
	if e := extension(t, p, "101"); e.HideNumber {
		t.Fatal("hide number still on")
	}

	// a switched off code is no longer recognized
	if _, err := p.st.SetFeatureCodes(ctx, []store.FeatureCode{{Feature: store.FeatDND, Code: "*76", Enabled: false}}); err != nil {
		t.Fatal(err)
	}
	p.srv.ReloadFeatureCodes(ctx)
	if _, _, ok := p.srv.matchFeature("*76"); ok {
		t.Fatal("disabled code still matches")
	}
	audit, _ := p.st.ListAudit(ctx, 50)
	found := false
	for _, e := range audit {
		found = found || e.Actor == "phone:101" && e.Details == "dnd=on"
	}
	if !found {
		t.Fatalf("no audit entry: %+v", audit)
	}
}

func TestBlocklistAndHiddenNumber(t *testing.T) {
	p := startPBX(t, 25760)
	prov := startProvider(t, 25790)
	ctx := context.Background()
	sub := p.bus.Subscribe(200, nil)
	p.srv.SetPasswordOpener(func(s string) (string, error) { return s, nil })
	p.srv.SetProvisioner(fakeProv{})
	tr := store.Trunk{Name: "Testprovider", Host: "127.0.0.1", Port: 25790, Transport: "udp", Username: provUser, PasswordEnc: provPass,
		FromDomain: provRealm, Register: true, RegisterExpiry: 300, BaseNumber: "4930123", CountryCode: "49", AreaCode: "30",
		NumberFormat: "e164", CIDPrefix: "0", Enabled: true}
	if err := p.st.SaveTrunk(ctx, &tr); err != nil {
		t.Fatal(err)
	}
	_ = p.st.SaveOutboundRoute(ctx, &store.OutboundRoute{Name: "Amt", Prefix: "0", StripPrefix: true, TrunkID: tr.ID, Enabled: true})
	_ = p.st.SaveInboundRoute(ctx, &store.InboundRoute{Name: "Zentrale", Number: "*", TargetType: "extension", Target: "101", Enabled: true})
	if err := p.srv.ReloadTrunks(ctx); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, sub, func(ev events.Event) bool {
		st, ok := ev.Data.(TrunkStatus)
		return ok && st.State == TrunkOK
	})
	a := newPhone(t, "101", p.addr, 25771)
	if res, err := a.register("pw101"); err != nil || res.StatusCode != 200 {
		t.Fatalf("registration: %v", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	inbound := func(caller string) (*sipgo.DialogClientSession, chan error) {
		in := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: fmt.Sprintf("%s%d", trunkContactPrefix, tr.ID), Host: "127.0.0.1", Port: 25760})
		in.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: caller, Host: provRealm}, Params: tagParams("tag", newID())})
		in.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: "+4930123", Host: provRealm}})
		in.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		in.SetBody(a.sdp("8"))
		d, err := prov.dcli.WriteInvite(cctx, in)
		if err != nil {
			t.Fatal(err)
		}
		errc := make(chan error, 1)
		go func() { errc <- d.WaitAnswer(cctx, sipgo.AnswerOptions{}) }()
		return d, errc
	}
	expectCode := func(errc chan error, code int) {
		t.Helper()
		select {
		case err := <-errc:
			var de *sipgo.ErrDialogResponse
			if !errorsAs(err, &de) || de.Res.StatusCode != code {
				t.Fatalf("want %d, got %v", code, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no response")
		}
	}

	// an unknown caller rings 101; then 101 blocks it with *30
	d, errc := inbound("+4917011111")
	ring := a.expectRing(t, 5*time.Second)
	<-answer(a, ring)
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	_ = d.Ack(cctx)
	_ = d.Bye(cctx)
	waitNoCalls(t, p)
	featureCall(t, a, "*30")
	list, _ := p.st.ListBlockEntries(ctx)
	if len(list) != 1 || list[0].Pattern != "0017011111" {
		t.Fatalf("block list after *30: %+v", list)
	}
	_, errc = inbound("+4917011111")
	expectCode(errc, 603)
	a.expectNoRing(t, 300*time.Millisecond)

	// a prefix in another format blocks a whole range
	if err := p.st.CreateBlockEntry(ctx, &store.BlockEntry{Pattern: "+49900*"}); err != nil {
		t.Fatal(err)
	}
	_, errc = inbound("+499001234")
	expectCode(errc, 603)

	// a VIP contact gets through although it is blocked
	vip := store.Contact{Name: "Boss", Mobile: "+49900777", VIPType: "extension", VIPTarget: "101"}
	if err := p.st.SaveContact(ctx, &vip); err != nil {
		t.Fatal(err)
	}
	d, errc = inbound("+49900777")
	ring = a.expectRing(t, 5*time.Second)
	_ = ring.Respond(486, "Busy Here", nil)
	<-errc
	_ = d
	waitNoCalls(t, p)

	// anonymous callers: allowed by default, rejected by policy
	if err := p.st.SetAnonymousPolicy(ctx, store.AnonymousPolicy{Action: "reject"}); err != nil {
		t.Fatal(err)
	}
	_, errc = inbound("anonymous")
	expectCode(errc, 603)

	time.Sleep(100 * time.Millisecond)
	list, _ = p.st.ListBlockEntries(ctx)
	hits := 0
	for _, b := range list {
		hits += b.Hits
	}
	if hits != 2 {
		t.Fatalf("hits: %+v", list)
	}
	recs, _ := p.st.ListCallRecords(ctx, "", 20)
	blocked := 0
	for _, r := range recs {
		if r.Result == "blocked" {
			blocked++
		}
	}
	if blocked != 3 {
		t.Fatalf("blocked calls in the log: %d %+v", blocked, recs)
	}

	// *31 withholds the number for one outside call
	oc := a.dial(t, "*3100301234567")
	var dP *sipgo.DialogServerSession
	select {
	case dP = <-prov.ringCh:
	case <-time.After(5 * time.Second):
		t.Fatal("provider gets no invite")
	}
	if f := dP.InviteRequest.From(); f.Address.User != "anonymous" {
		t.Fatalf("from: %v", f)
	}
	if h := dP.InviteRequest.GetHeader("Privacy"); h == nil || h.Value() != "id" {
		t.Fatal("no Privacy: id")
	}
	if h := dP.InviteRequest.GetHeader("P-Preferred-Identity"); h == nil {
		t.Fatal("no identity for the provider")
	}
	_ = dP.Respond(486, "Busy Here", nil)
	<-oc.err
}
