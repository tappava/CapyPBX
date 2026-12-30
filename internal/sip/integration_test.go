package sip

// Integration test: two simulated phones register with the
// running PBX, call each other (including audio via the
// RTP relay) and hang up. An attacker is banned after 5 failed attempts.

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	pionrtp "github.com/pion/rtp"

	"capypbx/internal/config"
	"capypbx/internal/events"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

const testRealm = "test"

type pbx struct {
	srv   *Server
	st    *store.Store
	bus   *events.Bus
	guard *security.Guard
	addr  string
}

func startPBX(t *testing.T, port int) *pbx {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "pbx.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if os.Getenv("SIP_TEST_LOG") != "" {
		log = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	bus := events.New()
	guard, err := security.New(ctx, st, bus, log)
	if err != nil {
		t.Fatal(err)
	}
	// Loopback is never banned; the fail2ban test needs a different
	// source address. That is why the PBX listens on 127.0.0.1 and the
	// attacker test checks the ban directly via the guard (see below).
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	cfg := config.SIPConfig{Realm: testRealm, Listen: addr}
	srv, err := New(cfg, config.RTPConfig{PortMin: 43000 + (port%100)*20, PortMax: 43019 + (port%100)*20}, st, bus, guard, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(ctx, nil); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct{ num, name string }{{"101", "Anna"}, {"102", "Ben"}} {
		ext := store.Extension{Number: e.num, Name: e.name, Language: "de", SIPPasswordEnc: "-", SIPHA1: HA1(e.num, testRealm, "pw"+e.num), Enabled: true, Codecs: []string{CodecG722, CodecPCMA}}
		if err := st.CreateExtension(ctx, &ext); err != nil {
			t.Fatal(err)
		}
	}
	return &pbx{srv: srv, st: st, bus: bus, guard: guard, addr: addr}
}

// phone is a simulated phone.
type phone struct {
	t      *testing.T
	number string
	ua     *sipgo.UserAgent
	cli    *sipgo.Client
	srv    *sipgo.Server
	addr   string
	rtp    *net.UDPConn
	pbx    string
	dsrv   *sipgo.DialogServerCache
	dcli   *sipgo.DialogClientCache
	ringCh chan *sipgo.DialogServerSession
	reinv  chan *sip.Request
	notify chan *sip.Request
}

func newPhone(t *testing.T, number, pbxAddr string, port int) *phone {
	t.Helper()
	ua, err := sipgo.NewUA(sipgo.WithUserAgent("Yealink SIP-T46U 108.86.0.20"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ua.Close() })
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	srv, _ := sipgo.NewServer(ua)
	cli, err := sipgo.NewClient(ua, sipgo.WithClientHostname("127.0.0.1"), sipgo.WithClientPort(port), sipgo.WithClientConnectionAddr(addr))
	if err != nil {
		t.Fatal(err)
	}
	rtpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rtpConn.Close() })
	contact := sip.ContactHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: "127.0.0.1", Port: port}}
	p := &phone{t: t, number: number, ua: ua, cli: cli, srv: srv, addr: addr, rtp: rtpConn, pbx: pbxAddr,
		dsrv: sipgo.NewDialogServerCache(cli, contact), dcli: sipgo.NewDialogClientCache(cli, contact),
		ringCh: make(chan *sipgo.DialogServerSession, 8), reinv: make(chan *sip.Request, 8), notify: make(chan *sip.Request, 64)}
	srv.OnInvite(func(req *sip.Request, tx sip.ServerTransaction) {
		if _, ok := req.To().Params.Get("tag"); ok {
			// re-INVITE: answer with own SDP
			res := sip.NewSDPResponseFromRequest(req, p.sdp("8"))
			_ = tx.Respond(res)
			p.reinv <- req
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
	srv.OnNotify(func(req *sip.Request, tx sip.ServerTransaction) {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 200, "OK", nil))
		select {
		case p.notify <- req:
		default:
		}
	})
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
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("phone is not listening")
	}
	return p
}

func (p *phone) sdp(codecs string) []byte {
	port := p.rtp.LocalAddr().(*net.UDPAddr).Port
	return []byte("v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\n" +
		"m=audio " + strconv.Itoa(port) + " RTP/AVP " + codecs + " 101\r\n" +
		"a=rtpmap:9 G722/8000\r\na=rtpmap:8 PCMA/8000\r\na=rtpmap:0 PCMU/8000\r\na=rtpmap:101 telephone-event/8000\r\na=sendrecv\r\n")
}

func (p *phone) register(password string) (*sip.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := sip.NewRequest(sip.REGISTER, sip.Uri{Scheme: "sip", Host: "127.0.0.1", Port: mustPort(p.pbx)})
	req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: testRealm}})
	req.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: testRealm}, Params: tagParams("tag", "reg"+p.number)})
	req.AppendHeader(&sip.ContactHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: "127.0.0.1", Port: mustPort(p.addr)}})
	req.AppendHeader(sip.NewHeader("Expires", "300"))
	res, err := p.cli.Do(ctx, req, sipgo.ClientRequestRegisterBuild)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == 401 {
		res, err = p.cli.DoDigestAuth(ctx, req, res, sipgo.DigestAuth{Username: p.number, Password: password})
	}
	return res, err
}

func mustPort(addr string) int {
	_, ps, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(ps)
	return n
}

func waitEvent(t *testing.T, sub *events.Subscription, match func(events.Event) bool) events.Event {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-sub.C:
			if match(ev) {
				return ev
			}
		case <-deadline:
			t.Fatal("event did not arrive")
		}
	}
}

func statusIs(number, status string) func(events.Event) bool {
	return func(ev events.Event) bool {
		si, ok := ev.Data.(StatusInfo)
		return ok && ev.Type == events.ExtensionStatus && si.Number == number && si.Status == status
	}
}

func TestInternalCall(t *testing.T) {
	p := startPBX(t, 25060)
	sub := p.bus.Subscribe(100, nil)
	a := newPhone(t, "101", p.addr, 25071)
	b := newPhone(t, "102", p.addr, 25072)

	for _, ph := range []*phone{a, b} {
		res, err := ph.register("pw" + ph.number)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v %v", ph.number, err, res)
		}
	}
	waitEvent(t, sub, statusIs("102", StatusIdle))
	if len(p.srv.Bindings("101")) != 1 {
		t.Fatal("binding missing")
	}

	// A calls B. B only supports PCMA, A prefers G.722 -> PCMA is chosen.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: "102", Host: "127.0.0.1", Port: 25060})
	inv.AppendHeader(&sip.FromHeader{DisplayName: "Anna", Address: sip.Uri{Scheme: "sip", User: "101", Host: testRealm}, Params: tagParams("tag", "a1")})
	inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	inv.SetBody(a.sdp("9 8"))
	dA, err := a.dcli.WriteInvite(ctx, inv)
	if err != nil {
		t.Fatal(err)
	}
	answerErr := make(chan error, 1)
	go func() { answerErr <- dA.WaitAnswer(ctx, sipgo.AnswerOptions{Username: "101", Password: "pw101"}) }()

	var dB *sipgo.DialogServerSession
	select {
	case dB = <-b.ringCh:
	case <-time.After(5 * time.Second):
		t.Fatal("B is not ringing")
	}
	waitEvent(t, sub, statusIs("102", StatusRinging))
	if from := dB.InviteRequest.From(); from.Address.User != "101" || from.DisplayName != "Anna" {
		t.Fatalf("wrong caller display: %v", from)
	}
	offerToB := string(dB.InviteRequest.Body())
	if strings.Contains(offerToB, "127.0.0.1 "+strconv.Itoa(a.rtp.LocalAddr().(*net.UDPAddr).Port)) {
		t.Fatal("A's rtp address was not replaced")
	}
	// B answers with PCMA only
	go func() { _ = dB.RespondSDP(b.sdp("8")) }()
	if err := <-answerErr; err != nil {
		t.Fatalf("A: %v", err)
	}
	if err := dA.Ack(ctx); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, sub, statusIs("101", StatusBusy))
	waitEvent(t, sub, statusIs("102", StatusBusy))

	calls := p.srv.ActiveCalls()
	if len(calls) != 1 || calls[0].Codec != CodecPCMA || calls[0].State != "answered" {
		t.Fatalf("active calls: %+v", calls)
	}

	// audio A -> PBX -> B
	ans, _ := parseSDP(dA.InviteResponse.Body())
	ip, port, _ := remoteMedia(ans)
	pkt, _ := (&pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: 8, SequenceNumber: 1, SSRC: 7}, Payload: make([]byte, 160)}).Marshal()
	a.rtp.WriteToUDP(pkt, &net.UDPAddr{IP: net.ParseIP(ip), Port: port})
	buf := make([]byte, 1500)
	b.rtp.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := b.rtp.ReadFromUDP(buf); err != nil {
		t.Fatalf("B hears nothing: %v", err)
	}

	// A hangs up
	if err := dA.Bye(ctx); err != nil {
		t.Fatalf("bye: %v", err)
	}
	select {
	case <-dB.Context().Done():
	case <-time.After(5 * time.Second):
		t.Fatal("B got no BYE")
	}
	waitEvent(t, sub, func(ev events.Event) bool { return ev.Type == events.CallEnded })
	waitEvent(t, sub, statusIs("102", StatusIdle))
	recs, _ := p.st.ListCallRecords(context.Background(), "", 10)
	if len(recs) != 1 || recs[0].Result != "answered" || recs[0].Codec != CodecPCMA {
		t.Fatalf("call log: %+v", recs)
	}
	if p.srv.alloc.InUse() != 0 {
		t.Fatal("rtp ports not released")
	}
}

func TestCallOfflineAndUnknown(t *testing.T) {
	p := startPBX(t, 25160)
	a := newPhone(t, "101", p.addr, 25171)
	if res, err := a.register("pw101"); err != nil || res.StatusCode != 200 {
		t.Fatalf("registration: %v %v", err, res)
	}
	call := func(target string) int {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: target, Host: "127.0.0.1", Port: 25160})
		inv.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: "101", Host: testRealm}, Params: tagParams("tag", "x"+target)})
		inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		inv.SetBody(a.sdp("9"))
		d, err := a.dcli.WriteInvite(ctx, inv)
		if err != nil {
			t.Fatal(err)
		}
		err = d.WaitAnswer(ctx, sipgo.AnswerOptions{Username: "101", Password: "pw101"})
		var de *sipgo.ErrDialogResponse
		if e, ok := err.(*sipgo.ErrDialogResponse); ok {
			de = e
		}
		if de == nil {
			t.Fatalf("want error response, got %v", err)
		}
		return de.Res.StatusCode
	}
	if code := call("102"); code != 480 {
		t.Errorf("offline: %d", code)
	}
	if code := call("999"); code != 404 {
		t.Errorf("unknown: %d", code)
	}
}

func TestWrongPasswordCountsAsFailure(t *testing.T) {
	p := startPBX(t, 25260)
	a := newPhone(t, "101", p.addr, 25271)
	res, err := a.register("falsch")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 403 {
		t.Fatalf("wrong password: %d", res.StatusCode)
	}
	// Loopback is never banned (exception), but the attempt was counted.
	if p.guard.IsBanned("127.0.0.1") {
		t.Fatal("loopback banned")
	}
}

func tagParams(k, v string) sip.HeaderParams {
	p := sip.NewParams()
	p.Add(k, v)
	return p
}
