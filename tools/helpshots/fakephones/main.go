// Command fakephones registers simulated SIP phones at a running PBX and
// places a few calls, so that screenshots for the built-in help show live
// status, active calls and a filled call log. It is only used by
// tools/helpshots and never in production.
//
// The plan is read as JSON from stdin:
//
//	{"pbx":"127.0.0.1:25060","realm":"capypbx",
//	 "phones":[{"number":"101","password":"...","port":26101}],
//	 "calls":[{"from":"101","to":"102","answer":true,"seconds":2}],
//	 "keep":[{"from":"101","to":"102"}]}
//
// "calls" run one after another and end on their own; "keep" calls stay
// up (answered) until the program is stopped. "ring" calls keep ringing.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
)

type plan struct {
	PBX    string `json:"pbx"`
	Realm  string `json:"realm"`
	Phones []struct {
		Number   string `json:"number"`
		Password string `json:"password"`
		Port     int    `json:"port"`
		Model    string `json:"model"`
		MAC      string `json:"mac"`
	} `json:"phones"`
	Calls []callPlan `json:"calls"`
	Keep  []callPlan `json:"keep"`
	Ring  []callPlan `json:"ring"`
}

type callPlan struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Answer  bool   `json:"answer"`
	Seconds int    `json:"seconds"`
}

type phone struct {
	number, password string
	model, mac       string
	port             int
	cli              *sipgo.Client
	dcli             *sipgo.DialogClientCache
	dsrv             *sipgo.DialogServerCache
	rtp              *net.UDPConn
	answer           chan bool // next incoming call: answer or keep ringing
}

func (p *phone) sdp() []byte {
	port := p.rtp.LocalAddr().(*net.UDPAddr).Port
	return []byte("v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\n" +
		"m=audio " + strconv.Itoa(port) + " RTP/AVP 9 8 101\r\n" +
		"a=rtpmap:9 G722/8000\r\na=rtpmap:8 PCMA/8000\r\na=rtpmap:101 telephone-event/8000\r\na=sendrecv\r\n")
}

func main() {
	var pl plan
	if err := json.NewDecoder(os.Stdin).Decode(&pl); err != nil {
		log.Fatal(err)
	}
	if pl.Realm == "" {
		pl.Realm = "capypbx"
	}
	_, ps, _ := net.SplitHostPort(pl.PBX)
	pbxPort, _ := strconv.Atoi(ps)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	phones := map[string]*phone{}
	for _, ph := range pl.Phones {
		model := ph.Model
		if model == "" {
			model = "Yealink SIP-T46U 108.86.0.20"
		}
		ua, err := sipgo.NewUA(sipgo.WithUserAgent(model))
		if err != nil {
			log.Fatal(err)
		}
		addr := fmt.Sprintf("127.0.0.1:%d", ph.Port)
		srv, _ := sipgo.NewServer(ua)
		cli, err := sipgo.NewClient(ua, sipgo.WithClientHostname("127.0.0.1"), sipgo.WithClientPort(ph.Port), sipgo.WithClientConnectionAddr(addr))
		if err != nil {
			log.Fatal(err)
		}
		rtp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			log.Fatal(err)
		}
		contact := sip.ContactHeader{Address: sip.Uri{Scheme: "sip", User: ph.Number, Host: "127.0.0.1", Port: ph.Port}}
		p := &phone{number: ph.Number, password: ph.Password, model: model, mac: ph.MAC, port: ph.Port, cli: cli, rtp: rtp,
			dcli: sipgo.NewDialogClientCache(cli, contact), dsrv: sipgo.NewDialogServerCache(cli, contact), answer: make(chan bool, 16)}
		phones[ph.Number] = p
		srv.OnInvite(func(req *sip.Request, tx sip.ServerTransaction) {
			if _, ok := req.To().Params.Get("tag"); ok {
				_ = tx.Respond(sip.NewSDPResponseFromRequest(req, p.sdp()))
				return
			}
			d, err := p.dsrv.ReadInvite(req, tx)
			if err != nil {
				return
			}
			_ = d.Respond(180, "Ringing", nil)
			ans := false
			select {
			case ans = <-p.answer:
			default:
			}
			if ans {
				time.Sleep(700 * time.Millisecond)
				_ = d.RespondSDP(p.sdp())
			}
			<-d.Context().Done()
		})
		srv.OnAck(func(req *sip.Request, tx sip.ServerTransaction) { _ = p.dsrv.ReadAck(req, tx) })
		srv.OnNotify(func(req *sip.Request, tx sip.ServerTransaction) {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 200, "OK", nil))
		})
		srv.OnOptions(func(req *sip.Request, tx sip.ServerTransaction) {
			_ = tx.Respond(sip.NewResponseFromRequest(req, 200, "OK", nil))
		})
		srv.OnBye(func(req *sip.Request, tx sip.ServerTransaction) {
			if err := p.dsrv.ReadBye(req, tx); err == nil {
				return
			}
			_ = p.dcli.ReadBye(req, tx)
		})
		ready := make(chan struct{})
		go func() {
			_ = srv.ListenAndServe(context.WithValue(ctx, sipgo.ListenReadyCtxKey, sipgo.ListenReadyCtxValue(ready)), "udp", addr)
		}()
		<-ready
		if err := register(ctx, p, pl.Realm, pbxPort); err != nil {
			log.Fatalf("register %s: %v", p.number, err)
		}
	}
	fmt.Println("registered")

	dial := func(c callPlan, hold bool) (*sipgo.DialogClientSession, error) {
		a, b := phones[c.From], phones[c.To]
		if a == nil {
			return nil, fmt.Errorf("unknown phone %s", c.From)
		}
		if b != nil {
			b.answer <- c.Answer || hold
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: c.To, Host: "127.0.0.1", Port: pbxPort})
		inv.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: a.number, Host: pl.Realm}, Params: tagParams(sip.GenerateTagN(8))})
		inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		inv.SetBody(a.sdp())
		d, err := a.dcli.WriteInvite(cctx, inv)
		if err != nil {
			return nil, err
		}
		if !c.Answer && !hold {
			go func() {
				wctx, wcancel := context.WithTimeout(ctx, time.Duration(max(c.Seconds, 2))*time.Second)
				defer wcancel()
				_ = d.WaitAnswer(wctx, sipgo.AnswerOptions{Username: a.number, Password: a.password})
				_ = d.Close()
			}()
			time.Sleep(time.Duration(max(c.Seconds, 2))*time.Second + 500*time.Millisecond)
			cctx2, cancel2 := context.WithTimeout(ctx, 3*time.Second)
			defer cancel2()
			_ = d.Bye(cctx2)
			return d, nil
		}
		if err := d.WaitAnswer(cctx, sipgo.AnswerOptions{Username: a.number, Password: a.password}); err != nil {
			return nil, err
		}
		if err := d.Ack(cctx); err != nil {
			return nil, err
		}
		return d, nil
	}

	for _, c := range pl.Calls {
		d, err := dial(c, false)
		if err != nil {
			log.Printf("call %s>%s: %v", c.From, c.To, err)
			continue
		}
		if c.Answer {
			time.Sleep(time.Duration(max(c.Seconds, 1)) * time.Second)
			bctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			_ = d.Bye(bctx)
			cancel()
		}
		time.Sleep(300 * time.Millisecond)
	}
	for _, c := range pl.Keep {
		if _, err := dial(c, true); err != nil {
			log.Printf("keep %s>%s: %v", c.From, c.To, err)
		}
	}
	for _, c := range pl.Ring {
		a := phones[c.From]
		inv := sip.NewRequest(sip.INVITE, sip.Uri{Scheme: "sip", User: c.To, Host: "127.0.0.1", Port: pbxPort})
		inv.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: a.number, Host: pl.Realm}, Params: tagParams(sip.GenerateTagN(8))})
		inv.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		inv.SetBody(a.sdp())
		d, err := a.dcli.WriteInvite(ctx, inv)
		if err != nil {
			log.Printf("ring %s>%s: %v", c.From, c.To, err)
			continue
		}
		go func() { _ = d.WaitAnswer(ctx, sipgo.AnswerOptions{Username: a.number, Password: a.password}) }()
	}
	fmt.Println("ready")
	<-ctx.Done()
}

func register(ctx context.Context, p *phone, realm string, pbxPort int) error {
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req := sip.NewRequest(sip.REGISTER, sip.Uri{Scheme: "sip", Host: "127.0.0.1", Port: pbxPort})
	req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: realm}})
	req.AppendHeader(&sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: realm}, Params: tagParams("reg" + p.number)})
	ct := &sip.ContactHeader{Address: sip.Uri{Scheme: "sip", User: p.number, Host: "127.0.0.1", Port: p.port}, Params: sip.NewParams()}
	if p.mac != "" {
		ct.Params.Add("+sip.instance", `"<urn:uuid:00000000-0000-1000-8000-`+p.mac+`>"`)
	}
	req.AppendHeader(ct)
	req.AppendHeader(sip.NewHeader("Expires", "3600"))
	req.AppendHeader(sip.NewHeader("User-Agent", p.model))
	res, err := p.cli.Do(rctx, req, sipgo.ClientRequestRegisterBuild)
	if err != nil {
		return err
	}
	if res.StatusCode == 401 {
		res, err = p.cli.DoDigestAuth(rctx, req, res, sipgo.DigestAuth{Username: p.number, Password: p.password})
		if err != nil {
			return err
		}
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func tagParams(tag string) sip.HeaderParams {
	p := sip.NewParams()
	p.Add("tag", tag)
	return p
}
