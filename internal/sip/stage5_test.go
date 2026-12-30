package sip

// Integration test stage 5: plug and play hands out the provisioning URL,
// BLF and MWI subscriptions get NOTIFYs, speed dial from the phonebook and
// the phonebook name on an inbound trunk call, VIP routing.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/phonebook"
	"capypbx/internal/store"
)

type fakeProv struct{}

func (fakeProv) PnPEnabled(context.Context) bool { return true }
func (fakeProv) URL(_ context.Context, host string) string {
	return "http://" + host + ":8080/prov/tok/"
}
func (fakeProv) DialString(_ context.Context, n string) string { return phonebook.DialString(n, "0") }
func (fakeProv) CountryCode(context.Context) string            { return "49" }

// expectNotify waits for a NOTIFY with the event whose body contains want
// ("!" in front: does not contain).
func (p *phone) expectNotify(t *testing.T, event, want string) *sip.Request {
	t.Helper()
	not := strings.HasPrefix(want, "!")
	want = strings.TrimPrefix(want, "!")
	deadline := time.After(5 * time.Second)
	for {
		select {
		case n := <-p.notify:
			if h := n.GetHeader("Event"); h != nil && strings.HasPrefix(h.Value(), event) && strings.Contains(string(n.Body()), want) != not {
				return n
			}
		case <-deadline:
			t.Fatalf("%s: no %s notify containing %q", p.number, event, want)
			return nil
		}
	}
}

func (p *phone) subscribe(t *testing.T, target, event string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := sip.NewRequest(sip.SUBSCRIBE, sip.Uri{Scheme: "sip", User: target, Host: "127.0.0.1", Port: mustPort(p.pbx)})
	req.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: testRealm}, Params: tagParams("tag", newID())})
	req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: target, Host: testRealm}})
	req.AppendHeader(&sip.ContactHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: "127.0.0.1", Port: mustPort(p.addr)}})
	req.AppendHeader(sip.NewHeader("Event", event))
	req.AppendHeader(sip.NewHeader("Expires", "600"))
	res, err := p.cli.Do(ctx, req)
	if err == nil && res.StatusCode == 401 {
		res, err = p.cli.DoDigestAuth(ctx, req, res, sipgo.DigestAuth{Username: p.number, Password: "pw" + p.number})
	}
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("subscribe %s %s: %v %v", target, event, res, err)
	}
}

func TestStage5PnPBLFPhonebook(t *testing.T) {
	p := startPBX(t, 25560)
	p.srv.SetProvisioner(fakeProv{})
	p.srv.SetPasswordOpener(func(s string) (string, error) { return s, nil })
	ctx := context.Background()
	a := newPhone(t, "101", p.addr, 25571)
	b := newPhone(t, "102", p.addr, 25572)

	// --- plug and play: an unconfigured phone asks for its provisioning URL ---
	{
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		req := sip.NewRequest(sip.SUBSCRIBE, sip.Uri{Scheme: "sip", User: "MAC805ec0123456", Host: "224.0.1.75"})
		req.SetDestination(p.addr)
		req.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: "805ec0123456", Host: "224.0.1.75"}, Params: tagParams("tag", "pnp1")})
		req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: "805ec0123456", Host: "224.0.1.75"}})
		req.AppendHeader(&sip.ContactHeader{Address: sip.Uri{Scheme: "sip", Host: "127.0.0.1", Port: 25571}})
		req.AppendHeader(sip.NewHeader("Event", `ua-profile;profile-type="device";vendor="Yealink";model="T46U";version="108.86.0.20"`))
		req.AppendHeader(sip.NewHeader("Expires", "0"))
		res, err := a.cli.Do(c, req)
		cancel()
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("pnp subscribe: %v %v", res, err)
		}
		n := a.expectNotify(t, "ua-profile", "/prov/tok/")
		if ct := n.ContentType(); ct == nil || ct.Value() != "application/url" {
			t.Fatalf("pnp content type: %v", ct)
		}
	}

	for _, ph := range []*phone{a, b} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("register %s: %v %v", ph.number, res, err)
		}
	}

	// --- BLF: 102 watches 101, sees it idle, then ringing with the caller ---
	b.subscribe(t, "101", "dialog")
	b.expectNotify(t, "dialog", "<dialog-info")
	// --- MWI subscription ---
	a.subscribe(t, "101", "message-summary")
	a.expectNotify(t, "message-summary", "Messages-Waiting: no")

	// --- speed dial *05 from the phonebook rings 101 ---
	if err := p.st.SaveContact(ctx, &store.Contact{Name: "Anna desk", Phone: "101", SpeedDial: "5"}); err != nil {
		t.Fatal(err)
	}
	oc := b.dial(t, "*05")
	d := a.expectRing(t, 3*time.Second)
	n := b.expectNotify(t, "dialog", "early")
	if !strings.Contains(string(n.Body()), "102") {
		t.Fatalf("ringing notify without the caller:\n%s", n.Body())
	}
	<-answer(a, d)
	oc.answered(t)
	b.expectNotify(t, "dialog", "confirmed")
	if err := oc.d.Bye(ctx); err != nil {
		t.Fatal(err)
	}
	b.expectNotify(t, "dialog", "!<dialog ") // idle again
	waitNoCalls(t, p)

	// --- inbound trunk call: name from the phonebook; VIP goes to 102 ---
	prov := startProvider(t, 25590)
	tr := store.Trunk{Name: "Testprovider", Host: "127.0.0.1", Port: 25590, Transport: "udp", Username: provUser, PasswordEnc: provPass,
		FromDomain: provRealm, Register: true, RegisterExpiry: 300, BaseNumber: "4930123", CountryCode: "49", AreaCode: "30",
		NumberFormat: "e164", CIDPrefix: "0", Enabled: true}
	if err := p.st.SaveTrunk(ctx, &tr); err != nil {
		t.Fatal(err)
	}
	if err := p.st.SaveInboundRoute(ctx, &store.InboundRoute{Name: "Main", Number: "*", TargetType: "extension", Target: "101", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.srv.ReloadTrunks(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "trunk registration", func() bool { prov.mu.Lock(); defer prov.mu.Unlock(); return prov.regs > 0 })
	if err := p.st.SaveContact(ctx, &store.Contact{Name: "Example Ltd.", Mobile: "+49 170 12345"}); err != nil {
		t.Fatal(err)
	}
	if err := p.st.SaveContact(ctx, &store.Contact{Name: "Boss", Phone: "+49 89 777777", VIPType: "extension", VIPTarget: "102"}); err != nil {
		t.Fatal(err)
	}
	call := func(from string, ph *phone, wantName string) {
		t.Helper()
		in := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: fmt.Sprintf("%s%d", trunkContactPrefix, tr.ID), Host: "127.0.0.1", Port: 25560})
		in.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: from, Host: provRealm}, Params: tagParams("tag", newID())})
		in.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: "+4930123", Host: provRealm}})
		in.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		in.SetBody(a.sdp("8"))
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		dIn, err := prov.dcli.WriteInvite(cctx, in)
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = dIn.WaitAnswer(cctx, sipgo.AnswerOptions{}) }()
		dr := ph.expectRing(t, 3*time.Second)
		if got := dr.InviteRequest.From().DisplayName; got != wantName {
			t.Fatalf("caller name on %s = %q, want %q", ph.number, got, wantName)
		}
		_ = dr.Respond(486, "Busy Here", nil)
		waitNoCalls(t, p)
	}
	call("+4917012345", a, "Example Ltd.")
	call("+4989777777", b, "Boss")
}
