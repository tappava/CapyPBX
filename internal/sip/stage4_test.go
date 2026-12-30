package sip

// Integration test stage 4 (definition of done): a caller presses 2 in the
// main menu, ends up in the support queue, hears their position
// and music, and after the overflow can leave a message that arrives
// by email. Also: an agent answers from the queue, simulator.

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emiago/sipgo/sip"
	pionrtp "github.com/pion/rtp"

	"capypbx/internal/mail"
	"capypbx/internal/media"
	"capypbx/internal/store"
)

// mediaPeer hears the PBX's audio and sends keys and speech.
type mediaPeer struct {
	p      *phone
	remote *net.UDPAddr
	loud   atomic.Int64 // packets with audible audio
	total  atomic.Int64
	seq    uint16
	ts     uint32
}

func newMediaPeer(t *testing.T, p *phone, answerSDP []byte) *mediaPeer {
	return newMediaPeerCodec(t, p, answerSDP, "g722")
}

func newMediaPeerCodec(t *testing.T, p *phone, answerSDP []byte, codecName string) *mediaPeer {
	t.Helper()
	sd, err := parseSDP(answerSDP)
	if err != nil {
		t.Fatal(err)
	}
	ip, port, err := remoteMedia(sd)
	if err != nil {
		t.Fatal(err)
	}
	mp := &mediaPeer{p: p, remote: &net.UDPAddr{IP: net.ParseIP(ip), Port: port}, ts: 1000}
	codec := media.NewCodec(codecName, 9)
	go func() {
		buf := make([]byte, 1500)
		var pkt pionrtp.Packet
		for {
			n, _, err := p.rtp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if pkt.Unmarshal(buf[:n]) != nil {
				continue
			}
			mp.total.Add(1)
			pcm := codec.Decode(pkt.Payload)
			var sum int64
			for _, v := range pcm {
				if v < 0 {
					v = -v
				}
				sum += int64(v)
			}
			if len(pcm) > 0 && sum/int64(len(pcm)) > 300 {
				mp.loud.Add(1)
			}
		}
	}()
	// the phone sends a packet right away so the PBX learns the address
	mp.speak(media.Silence(20 * time.Millisecond))
	return mp
}

func (mp *mediaPeer) send(pt uint8, payload []byte, ts uint32, marker bool) {
	mp.seq++
	raw, _ := (&pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: pt, SequenceNumber: mp.seq, Timestamp: ts, SSRC: 99, Marker: marker}, Payload: payload}).Marshal()
	_, _ = mp.p.rtp.WriteToUDP(raw, mp.remote)
}

// key presses a key (RFC 4733).
func (mp *mediaPeer) key(d rune) {
	ev := byte(strings.IndexRune("0123456789*#", d))
	mp.ts += 1600
	for i := 0; i < 3; i++ {
		flags := byte(10)
		if i == 2 {
			flags |= 0x80
		}
		mp.send(101, []byte{ev, flags, 0, byte(160 * (i + 1))}, mp.ts, i == 0)
		time.Sleep(20 * time.Millisecond)
	}
}

// speak sends audio in real time (G.722).
func (mp *mediaPeer) speak(a media.Audio) {
	c := media.NewCodec("g722", 9)
	for i := 0; i+media.FrameSamples <= len(a); i += media.FrameSamples {
		mp.ts += 160
		mp.send(9, c.Encode(a[i:i+media.FrameSamples]), mp.ts, false)
		time.Sleep(20 * time.Millisecond)
	}
}

func waitFor(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestIVRQueueOverflowVoicemail(t *testing.T) {
	p := startPBX(t, 25380)
	ctx := context.Background()
	smtp, err := mail.NewFakeServer()
	if err != nil {
		t.Fatal(err)
	}
	defer smtp.Close()
	host, port, _ := net.SplitHostPort(smtp.Addr)
	for k, v := range map[string]string{"mail.host": host, "mail.port": port, "mail.security": "none", "mail.from": "pbx@example.com"} {
		_ = p.st.SetSetting(ctx, k, v)
	}

	// support mailbox (own number), queue, main menu
	mb := store.Mailbox{Number: "800", Name: "Support", Enabled: true, Email: "support@example.com", AttachAudio: true, MaxSeconds: 60}
	if err := p.st.SaveMailbox(ctx, &mb); err != nil {
		t.Fatal(err)
	}
	q := store.Queue{Name: "Support", Number: "650", Strategy: store.StrategyLongestIdle, RingSeconds: 5, MaxWaitSeconds: 4,
		OverflowType: "voicemail", OverflowTarget: strconv.FormatInt(mb.ID, 10), AnnouncePosition: true, AnnounceSeconds: 30,
		ServiceLevelSeconds: 20, Agents: []store.Agent{{Number: "102"}}}
	if err := p.st.SaveQueue(ctx, &q); err != nil {
		t.Fatal(err)
	}
	menu := store.IVR{Name: "Main menu", Number: "500", TimeoutSeconds: 5, Retries: 2, Options: []store.IVROption{
		{Digit: "1", ActionType: "extension", Target: "102"},
		{Digit: "2", ActionType: "queue", Target: strconv.FormatInt(q.ID, 10)},
	}}
	if err := p.st.SaveIVR(ctx, &menu); err != nil {
		t.Fatal(err)
	}

	// simulator: 9 is wrong, then 2 -> queue
	steps, result, err := p.srv.SimulateIVR(ctx, menu.ID, "de", []string{"9", "2"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Type != "goto" || result.Target != "queue:"+strconv.FormatInt(q.ID, 10) {
		t.Fatalf("simulator: %+v %+v", result, steps)
	}
	sawInvalid := false
	for _, s := range steps {
		sawInvalid = sawInvalid || s.Type == "invalid"
	}
	if !sawInvalid {
		t.Fatalf("simulator without the invalid input: %+v", steps)
	}

	// caller 101 calls the main menu (agent 102 is not registered)
	a := newPhone(t, "101", p.addr, 25391)
	if res, err := a.register("pw101"); err != nil || res.StatusCode != 200 {
		t.Fatalf("registration: %v", err)
	}
	oc := a.dial(t, "500")
	oc.answered(t)
	if c := onlyCall(t, p); c.Local != "ivr" || c.Codec != "g722" {
		t.Fatalf("call: %+v", c)
	}
	mp := newMediaPeer(t, a, oc.d.InviteResponse.Body())
	time.Sleep(300 * time.Millisecond)
	mp.key('2')

	// queue: position 1, prompt and music arrive
	waitFor(t, 3*time.Second, "in the queue", func() bool {
		live := p.srv.QueueLiveState(ctx, q)
		return len(live.Waiting) == 1 && live.Waiting[0].Position == 1
	})
	before := mp.loud.Load()
	time.Sleep(1500 * time.Millisecond)
	if mp.loud.Load()-before < 20 {
		t.Fatalf("caller hears nothing (loud: %d of %d)", mp.loud.Load(), mp.total.Load())
	}

	// overflow after 4 s -> voicemail
	waitFor(t, 8*time.Second, "overflow to voicemail", func() bool {
		cs := p.srv.ActiveCalls()
		return len(cs) == 1 && cs[0].Local == "voicemail"
	})
	time.Sleep(300 * time.Millisecond)
	mp.key('#') // skip the greeting
	time.Sleep(600 * time.Millisecond)
	mp.speak(media.Tone(440, 2*time.Second, 0.3))
	mp.key('#')

	select {
	case msg := <-smtp.Messages():
		if !strings.Contains(msg, "support@example.com") || !strings.Contains(msg, "audio/wav") {
			t.Fatalf("email without recipient/attachment:\n%.400s", msg)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("no email arrived")
	}
	vms, _ := p.st.ListVoicemails(ctx, mb.ID)
	if len(vms) != 1 || vms[0].CallerNumber != "101" || vms[0].DurationS < 1 || !vms[0].Emailed {
		t.Fatalf("message: %+v", vms)
	}
	_ = oc.d.Bye(ctx)
	waitNoCalls(t, p)
	st, _ := p.st.GetQueueStats(ctx, q.ID, 20, time.Now().Add(-time.Hour))
	if st.Calls != 1 || st.Overflow != 1 {
		t.Fatalf("statistics: %+v", st)
	}
	recs, _ := p.st.ListCallRecords(ctx, "", 5)
	if len(recs) != 1 || recs[0].Result != "answered" {
		t.Fatalf("call log: %+v", recs)
	}
}

func TestQueueAgentAnswers(t *testing.T) {
	p := startPBX(t, 25480)
	ctx := context.Background()
	q := store.Queue{Name: "Vertrieb", Number: "651", Strategy: store.StrategySimultaneous, RingSeconds: 10, MaxWaitSeconds: 30,
		ServiceLevelSeconds: 20, WrapupSeconds: 0, Agents: []store.Agent{{Number: "102"}}}
	if err := p.st.SaveQueue(ctx, &q); err != nil {
		t.Fatal(err)
	}
	a := newPhone(t, "101", p.addr, 25491)
	b := newPhone(t, "102", p.addr, 25492)
	for _, ph := range []*phone{a, b} {
		if res, err := ph.register("pw" + ph.number); err != nil || res.StatusCode != 200 {
			t.Fatalf("registration %s: %v", ph.number, err)
		}
	}
	// the agent logs out with *46: then nothing rings
	off := b.dial(t, "*46")
	off.answered(t)
	waitNoCalls(t, p)
	if qq, _ := p.st.GetQueue(ctx, q.ID); qq.Agents[0].LoggedIn {
		t.Fatal("agent still logged in")
	}
	_ = p.st.SetAgentState
	on := b.dial(t, "*45")
	on.answered(t)
	waitNoCalls(t, p)

	oc := a.dial(t, "651")
	oc.answered(t)
	d := b.expectRing(t, 8*time.Second)
	answer(b, d)
	waitFor(t, 5*time.Second, "agent connected", func() bool {
		cs := p.srv.ActiveCalls()
		return len(cs) == 1 && cs[0].Local == "" && cs[0].To.Number == "102"
	})
	// hold: A sends sendonly, B hears hold music
	mb := newMediaPeerCodec(t, b, d.InviteRequest.Body(), "pcma")
	hold := func(dir string) {
		sdp := strings.Replace(string(a.sdp("9 8")), "a=sendrecv", "a="+dir, 1)
		req := sip.NewRequest(sip.INVITE, oc.d.InviteResponse.Contact().Address)
		req.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		req.SetBody([]byte(sdp))
		res, err := oc.d.Do(ctx, req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("re-invite %s: %v %v", dir, err, res)
		}
		ack := sip.NewRequest(sip.ACK, oc.d.InviteResponse.Contact().Address)
		ack.AppendHeader(&sip.CSeqHeader{SeqNo: req.CSeq().SeqNo, MethodName: sip.ACK})
		_ = oc.d.WriteRequest(ack)
	}
	time.Sleep(300 * time.Millisecond) // drain old packets (prompts from *45/*46)
	base := mb.loud.Load()
	time.Sleep(300 * time.Millisecond)
	if l := mb.loud.Load() - base; l > 0 {
		t.Fatalf("B already hears something before hold: %d", l)
	}
	hold("sendonly")
	waitFor(t, 3*time.Second, "hold music for the held party", func() bool { return mb.loud.Load()-base > 25 })
	hold("sendrecv")
	time.Sleep(300 * time.Millisecond)
	n := mb.total.Load()
	time.Sleep(500 * time.Millisecond)
	if mb.total.Load()-n > 3 {
		t.Fatalf("hold music keeps playing after resume: %d", mb.total.Load()-n)
	}

	_ = oc.d.Bye(ctx)
	ended(t, d.Context(), "agent after hangup")
	waitNoCalls(t, p)
	st, _ := p.st.GetQueueStats(ctx, q.ID, 20, time.Now().Add(-time.Hour))
	if st.Answered != 1 || st.ServiceLevel != 1 {
		t.Fatalf("statistics: %+v", st)
	}
}
