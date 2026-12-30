package media

import (
	"context"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	pionrtp "github.com/pion/rtp"
)

func TestG711RoundTrip(t *testing.T) {
	for _, name := range []string{"pcma", "pcmu"} {
		c := NewCodec(name, 8)
		in := Tone(440, 100*time.Millisecond, 0.5)
		var out Audio
		for i := 0; i+FrameSamples <= len(in); i += FrameSamples {
			p := c.Encode(in[i : i+FrameSamples])
			if len(p) != 160 {
				t.Fatalf("%s: payload %d", name, len(p))
			}
			out = append(out, c.Decode(p)...)
		}
		if e := relErr(in[400:1200], out[400:1200]); e > 0.1 {
			t.Fatalf("%s: error %.3f", name, e)
		}
	}
}

func TestG722RoundTrip(t *testing.T) {
	enc := NewCodec("g722", 9)
	dec := NewCodec("g722", 9)
	in := Tone(1000, 200*time.Millisecond, 0.5)
	var out Audio
	for i := 0; i+FrameSamples <= len(in); i += FrameSamples {
		p := enc.Encode(in[i : i+FrameSamples])
		if len(p) != 160 {
			t.Fatalf("payload %d", len(p))
		}
		out = append(out, dec.Decode(p)...)
	}
	// G.722 has delay; compare energy
	if math.Abs(rms(out[1000:3000])-rms(in[1000:3000]))/rms(in[1000:3000]) > 0.2 {
		t.Fatalf("energy: %v vs %v", rms(out[1000:3000]), rms(in[1000:3000]))
	}
}

func TestWAVRoundTripAndResample(t *testing.T) {
	a := Tone(500, time.Second, 0.3)
	b, err := Decode(EncodeWAV(a))
	if err != nil || len(b) != len(a) {
		t.Fatalf("wav: %v %d", err, len(b))
	}
	// 8 kHz WAV is upsampled to 16 kHz
	half := make([]float64, 4000)
	r := resample(half, 8000)
	if len(r) != 8000 {
		t.Fatalf("resample: %d", len(r))
	}
	if _, err := Decode([]byte("hello world, not an audio file")); err == nil {
		t.Fatal("want format error")
	}
}

func TestPlaylistInterjects(t *testing.T) {
	p := Playlist{Tracks: []Audio{Tone(300, 3*time.Second, 0.2)}, Interject: Tone(800, 200*time.Millisecond, 0.2), Every: time.Second}
	src := p.Source()
	f := make([]int16, FrameSamples)
	saw := false
	for i := 0; i < 200; i++ {
		src.Fill(f)
		if ps := src.(*playlistSource); ps.inInt {
			saw = true
		}
	}
	if !saw {
		t.Fatal("no interjection")
	}
}

func TestSessionDTMFAndRecord(t *testing.T) {
	var mu sync.Mutex
	var sent [][]byte
	s := NewSession(NewCodec("pcma", 8), 101, func(b []byte) {
		mu.Lock()
		sent = append(sent, b)
		mu.Unlock()
	})
	defer s.Close()
	// key 5, repeated three times (same timestamp) + end
	for i := 0; i < 3; i++ {
		p := pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: 101, SequenceNumber: uint16(i), Timestamp: 1000}, Payload: []byte{5, 10, 0, 160}}
		raw, _ := p.Marshal()
		s.Receive(raw)
	}
	d, err := s.ReadDigit(context.Background(), time.Second)
	if err != nil || d != '5' {
		t.Fatalf("key: %q %v", d, err)
	}
	if d, _ := s.ReadDigit(context.Background(), 100*time.Millisecond); d != 0 {
		t.Fatalf("detected twice: %q", d)
	}
	// recording: send audio, then press #
	go func() {
		c := NewCodec("pcma", 8)
		tone := Tone(440, 500*time.Millisecond, 0.3)
		for i := 0; i+FrameSamples <= len(tone); i += FrameSamples {
			p := pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: 8, SequenceNumber: uint16(i)}, Payload: c.Encode(tone[i : i+FrameSamples])}
			raw, _ := p.Marshal()
			s.Receive(raw)
			time.Sleep(2 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		p := pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: 101, Timestamp: 5000}, Payload: []byte{11, 10, 0, 160}}
		raw, _ := p.Marshal()
		s.Receive(raw)
	}()
	rec, key := s.Record(context.Background(), 5*time.Second, 0)
	if key != '#' || rec.Duration() < 400*time.Millisecond {
		t.Fatalf("recording: %q %v", key, rec.Duration())
	}
	// play a prompt: packets go out
	if _, err := s.Play(context.Background(), Clip(Tone(440, 100*time.Millisecond, 0.3)), false); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	n := len(sent)
	mu.Unlock()
	if n < 5 {
		t.Fatalf("too few packets: %d", n)
	}
}

func rms(a Audio) float64 {
	var s float64
	for _, v := range a {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(a)))
}

func relErr(a, b Audio) float64 {
	var e, s float64
	for i := range a {
		d := float64(a[i]) - float64(b[i])
		e += d * d
		s += float64(a[i]) * float64(a[i])
	}
	return math.Sqrt(e / s)
}

func TestMP3(t *testing.T) {
	data, err := os.ReadFile("testdata/ton.mp3")
	if err != nil {
		t.Fatal(err)
	}
	a, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if d := a.Duration(); d < 400*time.Millisecond || d > 700*time.Millisecond {
		t.Fatalf("duration %v", d)
	}
}
