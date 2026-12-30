package sip

// Integration test trunk: a simulated provider requires digest authentication
// for REGISTER and INVITE. The PBX registers, extension 101 calls
// out, then a call comes in from the provider.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"capypbx/internal/events"
	"capypbx/internal/store"
)

type provider struct {
	addr    string
	cli     *sipgo.Client
	dsrv    *sipgo.DialogServerCache
	dcli    *sipgo.DialogClientCache
	ringCh  chan *sipgo.DialogServerSession
	mu      sync.Mutex
	regs    int
	contact string
}

const provUser, provPass, provRealm = "4930123", "geheim", "provider.test"

func startProvider(t *testing.T, port int) *provider {
	t.Helper()
	ua, err := sipgo.NewUA(sipgo.WithUserAgent("Provider"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ua.Close() })
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	srv, _ := sipgo.NewServer(ua)
	cli, _ := sipgo.NewClient(ua, sipgo.WithClientHostname("127.0.0.1"), sipgo.WithClientPort(port), sipgo.WithClientConnectionAddr(addr))
	contact := sip.ContactHeader{Address: sip.Uri{Scheme: "sip", Host: "127.0.0.1", Port: port}}
	p := &provider{addr: addr, cli: cli, dsrv: sipgo.NewDialogServerCache(cli, contact), dcli: sipgo.NewDialogClientCache(cli, contact),
		ringCh: make(chan *sipgo.DialogServerSession, 1)}
	ha1 := HA1(provUser, provRealm, provPass)
	authed := func(req *sip.Request, tx sip.ServerTransaction, hdr, chal string, code int) bool {
		h := req.GetHeader(hdr)
		if h != nil {
			if c, err := parseCredentials(h.Value()); err == nil && c.Username == provUser && c.verify(string(req.Method), ha1) {
				return true
			}
		}
		res := sip.NewResponseFromRequest(req, code, "Unauthorized", nil)
		res.AppendHeader(sip.NewHeader(chal, challenge(provRealm, newID(), false)))
		_ = tx.Respond(res)
		return false
	}
	srv.OnRegister(func(req *sip.Request, tx sip.ServerTransaction) {
		if !authed(req, tx, "Authorization", "WWW-Authenticate", 401) {
			return
		}
		p.mu.Lock()
		p.regs++
		if c := req.Contact(); c != nil {
			p.contact = c.Address.String()
		}
		p.mu.Unlock()
		res := sip.NewResponseFromRequest(req, 200, "OK", nil)
		res.AppendHeader(sip.NewHeader("Expires", "120"))
		_ = tx.Respond(res)
	})
	srv.OnInvite(func(req *sip.Request, tx sip.ServerTransaction) {
		if !authed(req, tx, "Proxy-Authorization", "Proxy-Authenticate", 407) {
			return
		}
		d, err := p.dsrv.ReadInvite(req, tx)
		if err != nil {
			return
		}
		_ = d.Respond(180, "Ringing", nil)
		p.ringCh <- d
		<-d.Context().Done()
	})
	srv.OnAck(func(req *sip.Request, tx sip.ServerTransaction) { _ = p.dsrv.ReadAck(req, tx) })
	srv.OnBye(func(req *sip.Request, tx sip.ServerTransaction) {
		if err := p.dsrv.ReadBye(req, tx); err == nil {
			return
		}
		_ = p.dcli.ReadBye(req, tx)
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ready := make(chan struct{})
	go func() {
		_ = srv.ListenAndServe(context.WithValue(ctx, sipgo.ListenReadyCtxKey, sipgo.ListenReadyCtxValue(ready)), "udp", addr)
	}()
	<-ready
	return p
}

func TestTrunkOutboundInbound(t *testing.T) {
	p := startPBX(t, 25160)
	prov := startProvider(t, 25190)
	ctx := context.Background()
	sub := p.bus.Subscribe(200, nil)
	p.srv.SetPasswordOpener(func(s string) (string, error) { return s, nil })

	tr := store.Trunk{Name: "Testprovider", Host: "127.0.0.1", Port: 25190, Transport: "udp", Username: provUser, PasswordEnc: provPass,
		FromDomain: provRealm, Register: true, RegisterExpiry: 300, BaseNumber: "4930123", CountryCode: "49", AreaCode: "30",
		NumberFormat: "e164", CIDPrefix: "0", Enabled: true}
	if err := p.st.SaveTrunk(ctx, &tr); err != nil {
		t.Fatal(err)
	}
	if err := p.st.SaveOutboundRoute(ctx, &store.OutboundRoute{Name: "Amt", Prefix: "0", StripPrefix: true, TrunkID: tr.ID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.st.SaveInboundRoute(ctx, &store.InboundRoute{Name: "Zentrale", Number: "*", TargetType: "extension", Target: "101", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.srv.ReloadTrunks(ctx); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, sub, func(ev events.Event) bool {
		st, ok := ev.Data.(TrunkStatus)
		return ok && st.State == TrunkOK
	})
	prov.mu.Lock()
	if prov.regs != 1 || prov.contact == "" {
		t.Fatalf("registration at the provider: %d %q", prov.regs, prov.contact)
	}
	prov.mu.Unlock()

	a := newPhone(t, "101", p.addr, 25171)
	if res, err := a.register("pw101"); err != nil || res.StatusCode != 200 {
		t.Fatalf("registration 101: %v %v", err, res)
	}

	// --- outbound: 101 dials 0 + 030 1234567 ---
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: "00301234567", Host: "127.0.0.1", Port: 25160})
	inv.AppendHeader(&sip.FromHeader{DisplayName: "Anna", Address: sip.Uri{Scheme: "sip", User: "101", Host: testRealm}, Params: tagParams("tag", "out1")})
	inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	inv.SetBody(a.sdp("9 8"))
	dA, err := a.dcli.WriteInvite(cctx, inv)
	if err != nil {
		t.Fatal(err)
	}
	answerErr := make(chan error, 1)
	go func() { answerErr <- dA.WaitAnswer(cctx, sipgo.AnswerOptions{Username: "101", Password: "pw101"}) }()
	var dP *sipgo.DialogServerSession
	select {
	case dP = <-prov.ringCh:
	case <-time.After(5 * time.Second):
		t.Fatal("provider gets no invite")
	}
	if u := dP.InviteRequest.Recipient.User; u != "+49301234567" {
		t.Fatalf("dialed number at the provider: %q", u)
	}
	if f := dP.InviteRequest.From(); f.Address.User != provUser {
		t.Fatalf("caller at the provider: %v", f)
	}
	go func() { _ = dP.RespondSDP(a.sdp("8")) }()
	if err := <-answerErr; err != nil {
		t.Fatalf("101: %v", err)
	}
	_ = dA.Ack(cctx)
	calls := p.srv.ActiveCalls()
	if len(calls) != 1 || calls[0].Direction != "outbound" || calls[0].Trunk != "Testprovider" {
		t.Fatalf("active calls: %+v", calls)
	}
	if st := p.srv.TrunkStatuses()[tr.ID]; st.ActiveCalls != 1 {
		t.Fatalf("channels: %+v", st)
	}
	_ = dA.Bye(cctx)
	select {
	case <-dP.Context().Done():
	case <-time.After(5 * time.Second):
		t.Fatal("provider gets no bye")
	}
	waitEvent(t, sub, func(ev events.Event) bool { return ev.Type == events.CallEnded })

	// --- inbound: the provider calls the base number ---
	in := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: fmt.Sprintf("%s%d", trunkContactPrefix, tr.ID), Host: "127.0.0.1", Port: 25160})
	in.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: "+4917012345", Host: provRealm}, Params: tagParams("tag", "in1")})
	in.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: "+4930123", Host: provRealm}})
	in.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	in.SetBody(a.sdp("8"))
	dIn, err := prov.dcli.WriteInvite(cctx, in)
	if err != nil {
		t.Fatal(err)
	}
	inErr := make(chan error, 1)
	go func() { inErr <- dIn.WaitAnswer(cctx, sipgo.AnswerOptions{}) }()
	var dRing *sipgo.DialogServerSession
	select {
	case dRing = <-a.ringCh:
	case <-time.After(5 * time.Second):
		t.Fatal("101 is not ringing")
	}
	if u := dRing.InviteRequest.From().Address.User; u != "0017012345" {
		t.Fatalf("caller number on the phone: %q", u)
	}
	go func() { _ = dRing.RespondSDP(a.sdp("8")) }()
	if err := <-inErr; err != nil {
		t.Fatalf("provider: %v", err)
	}
	_ = dIn.Ack(cctx)
	_ = dIn.Bye(cctx)
	select {
	case <-dRing.Context().Done():
	case <-time.After(5 * time.Second):
		t.Fatal("101 gets no bye")
	}
	waitEvent(t, sub, func(ev events.Event) bool { return ev.Type == events.CallEnded })
	time.Sleep(100 * time.Millisecond)
	recs, _ := p.st.ListCallRecords(ctx, "", 10)
	if len(recs) != 2 || recs[0].Direction != "inbound" || recs[1].Direction != "outbound" || recs[0].TrunkID == nil {
		t.Fatalf("call log: %+v", recs)
	}

	// without mobile permission 0171... is rejected
	ext, _ := p.st.GetExtensionByNumber(ctx, "101")
	perm := store.DefaultPermissions
	perm.Mobile = false
	if err := p.st.SetPermissions(ctx, ext.ID, perm); err != nil {
		t.Fatal(err)
	}
	inv2 := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: "001711234567", Host: "127.0.0.1", Port: 25160})
	inv2.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: "101", Host: testRealm}, Params: tagParams("tag", "out2")})
	inv2.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	inv2.SetBody(a.sdp("8"))
	d2, err := a.dcli.WriteInvite(cctx, inv2)
	if err != nil {
		t.Fatal(err)
	}
	err = d2.WaitAnswer(cctx, sipgo.AnswerOptions{Username: "101", Password: "pw101"})
	var de *sipgo.ErrDialogResponse
	if !errorsAs(err, &de) || de.Res.StatusCode != 403 {
		t.Fatalf("want 403, got %v", err)
	}
}

func errorsAs(err error, target any) bool { return errors.As(err, target) }
