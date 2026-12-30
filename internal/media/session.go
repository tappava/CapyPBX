package media

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"sync"
	"time"

	pionrtp "github.com/pion/rtp"
)

// Source delivers audio in 20 ms blocks. Fill fills frame and reports false
// when the source has ended.
type Source interface {
	Fill(frame []int16) bool
}

// clip is an audio piece played once.
type clipSource struct {
	a   Audio
	pos int
}

func (c *clipSource) Fill(f []int16) bool {
	if c.pos >= len(c.a) {
		return false
	}
	n := copy(f, c.a[c.pos:])
	clear(f[n:])
	c.pos += n
	return true
}

// Clip plays an audio piece once.
func Clip(a Audio) Source { return &clipSource{a: a} }

// Loop plays an audio piece endlessly.
func Loop(a Audio) Source { return &loopSource{a: a} }

type loopSource struct {
	a   Audio
	pos int
}

func (l *loopSource) Fill(f []int16) bool {
	if len(l.a) == 0 {
		clear(f)
		return true
	}
	for i := range f {
		f[i] = l.a[l.pos]
		l.pos = (l.pos + 1) % len(l.a)
	}
	return true
}

// ErrHangup: the other party is gone (context ended).
var ErrHangup = errors.New("hung up")

// Session plays audio to a remote party and receives its audio and
// key presses. It sends a packet every 20 ms (silence when nothing is playing).
type Session struct {
	codec  Codec
	dtmfPT int // -1 = no RFC 4733 key events
	send   func([]byte)

	in     chan []byte
	digits chan rune

	mu       sync.Mutex
	fg       Source        // foreground (Play)
	fgDone   chan struct{} // closed when fg has ended
	bg       Source        // background (music)
	rec      *Audio
	recLevel []int // level per 20 ms during recording
	listen   func(pcm []int16)

	lastEventTS uint32
	haveEvent   bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewSession starts a session. send sends a finished RTP packet to the
// remote party. dtmfPT is the payload type for telephone-event (-1 = none).
func NewSession(codec Codec, dtmfPT int, send func([]byte)) *Session {
	s := &Session{codec: codec, dtmfPT: dtmfPT, send: send,
		in: make(chan []byte, 64), digits: make(chan rune, 32)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.wg.Add(2)
	go s.sender()
	go s.receiver()
	return s
}

// Close ends the session.
func (s *Session) Close() {
	s.cancel()
	s.wg.Wait()
}

// Receive hands over a received RTP packet (copied; never blocks).
func (s *Session) Receive(pkt []byte) {
	b := append([]byte(nil), pkt...)
	select {
	case s.in <- b:
	default:
	}
}

// Digits returns detected key presses.
func (s *Session) Digits() <-chan rune { return s.digits }

// ClearDigits discards keys already pressed.
func (s *Session) ClearDigits() {
	for {
		select {
		case <-s.digits:
		default:
			return
		}
	}
}

func (s *Session) sender() {
	defer s.wg.Done()
	var b [4]byte
	_, _ = rand.Read(b[:])
	ssrc := binary.BigEndian.Uint32(b[:])
	_, _ = rand.Read(b[:])
	seq := binary.BigEndian.Uint16(b[:2])
	ts := binary.BigEndian.Uint32(b[:])
	step := uint32(s.codec.ClockRate() / 50)
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	frame := make([]int16, FrameSamples)
	first := true
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
		}
		s.next(frame)
		pkt := pionrtp.Packet{
			Header:  pionrtp.Header{Version: 2, PayloadType: s.codec.PayloadType(), SequenceNumber: seq, Timestamp: ts, SSRC: ssrc, Marker: first},
			Payload: s.codec.Encode(frame),
		}
		first = false
		seq++
		ts += step
		if raw, err := pkt.Marshal(); err == nil {
			s.send(raw)
		}
	}
}

// next fills a block from the foreground or background.
func (s *Session) next(frame []int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fg != nil {
		if s.fg.Fill(frame) {
			return
		}
		s.fg = nil
		close(s.fgDone)
	}
	if s.bg != nil && s.bg.Fill(frame) {
		return
	}
	clear(frame)
}

func (s *Session) receiver() {
	defer s.wg.Done()
	var p pionrtp.Packet
	for {
		select {
		case <-s.ctx.Done():
			return
		case raw := <-s.in:
			if p.Unmarshal(raw) != nil {
				continue
			}
			if s.dtmfPT >= 0 && int(p.PayloadType) == s.dtmfPT {
				s.dtmf(&p)
				continue
			}
			if p.PayloadType != s.codec.PayloadType() {
				continue
			}
			s.mu.Lock()
			var pcm []int16
			if s.rec != nil || s.listen != nil {
				pcm = s.codec.Decode(p.Payload)
			}
			if s.rec != nil {
				*s.rec = append(*s.rec, pcm...)
				s.recLevel = append(s.recLevel, level(pcm))
			}
			listen := s.listen
			s.mu.Unlock()
			if listen != nil {
				listen(pcm)
			}
		}
	}
}

// dtmf evaluates a telephone-event packet (RFC 4733). A key press has
// a fixed timestamp; it is reported on the first packet.
func (s *Session) dtmf(p *pionrtp.Packet) {
	if len(p.Payload) < 4 {
		return
	}
	if s.haveEvent && p.Timestamp == s.lastEventTS {
		return
	}
	s.haveEvent, s.lastEventTS = true, p.Timestamp
	ev := p.Payload[0]
	var d rune
	switch {
	case ev <= 9:
		d = rune('0' + ev)
	case ev == 10:
		d = '*'
	case ev == 11:
		d = '#'
	case ev >= 12 && ev <= 15:
		d = rune('A' + ev - 12)
	default:
		return
	}
	select {
	case s.digits <- d:
	default:
	}
}

func level(pcm []int16) int {
	var sum int64
	for _, v := range pcm {
		x := int64(v)
		if x < 0 {
			x = -x
		}
		sum += x
	}
	if len(pcm) == 0 {
		return 0
	}
	return int(sum / int64(len(pcm)))
}

// SetListener hands every received audio block (decoded) to f; nil stops it.
func (s *Session) SetListener(f func(pcm []int16)) {
	s.mu.Lock()
	s.listen = f
	s.mu.Unlock()
}

// Level returns the average absolute level of a block.
func Level(pcm []int16) int { return level(pcm) }

// SetBackground sets the background source (e.g. hold music); nil = silence.
func (s *Session) SetBackground(src Source) {
	s.mu.Lock()
	s.bg = src
	s.mu.Unlock()
}

// Stop aborts the running prompt.
func (s *Session) Stop() {
	s.mu.Lock()
	if s.fg != nil {
		s.fg = nil
		close(s.fgDone)
	}
	s.mu.Unlock()
}

// Play plays a source in the foreground. With interrupt=true a key press
// aborts it; the key is returned (and does not stay in the buffer).
func (s *Session) Play(ctx context.Context, src Source, interrupt bool) (rune, error) {
	done := make(chan struct{})
	s.mu.Lock()
	if s.fg != nil {
		close(s.fgDone)
	}
	s.fg, s.fgDone = src, done
	s.mu.Unlock()
	var digits <-chan rune
	if interrupt {
		digits = s.digits
	}
	select {
	case <-done:
		return 0, nil
	case d := <-digits:
		s.Stop()
		return d, nil
	case <-ctx.Done():
		s.Stop()
		return 0, ErrHangup
	case <-s.ctx.Done():
		return 0, ErrHangup
	}
}

// PlayAll plays several pieces one after another (interruptible).
func (s *Session) PlayAll(ctx context.Context, interrupt bool, parts ...Audio) (rune, error) {
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		d, err := s.Play(ctx, Clip(p), interrupt)
		if d != 0 || err != nil {
			return d, err
		}
	}
	return 0, nil
}

// ReadDigit waits for a key press (0 on timeout).
func (s *Session) ReadDigit(ctx context.Context, timeout time.Duration) (rune, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case d := <-s.digits:
		return d, nil
	case <-t.C:
		return 0, nil
	case <-ctx.Done():
		return 0, ErrHangup
	}
}

// ReadDigits collects up to max keys. Ends on '#', after interDigit without
// another key, or at max. first is a first key already pressed.
func (s *Session) ReadDigits(ctx context.Context, first rune, max int, timeout, interDigit time.Duration) (string, error) {
	out := ""
	if first != 0 {
		if first == '#' {
			return "", nil
		}
		out = string(first)
	}
	for len(out) < max {
		wait := timeout
		if out != "" {
			wait = interDigit
		}
		d, err := s.ReadDigit(ctx, wait)
		if err != nil {
			return out, err
		}
		if d == 0 || d == '#' {
			break
		}
		out += string(d)
	}
	return out, nil
}

// Record records until '#' (or another key) is pressed, maxDur
// is reached, there is silence for the silence duration (0 = off) or the context ends.
// Returns the recording and the key that ended it.
func (s *Session) Record(ctx context.Context, maxDur, silence time.Duration) (Audio, rune) {
	var buf Audio
	s.mu.Lock()
	s.rec, s.recLevel = &buf, nil
	s.mu.Unlock()
	stop := func() Audio {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.rec = nil
		return append(Audio(nil), buf...)
	}
	deadline := time.NewTimer(maxDur)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case d := <-s.digits:
			return stop(), d
		case <-deadline.C:
			return stop(), 0
		case <-ctx.Done():
			return stop(), 0
		case <-s.ctx.Done():
			return stop(), 0
		case <-tick.C:
			if silence > 0 && s.silentFor() >= silence {
				return stop(), 0
			}
		}
	}
}

// silentFor: how long only silence came at the end of the recording.
func (s *Session) silentFor() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for i := len(s.recLevel) - 1; i >= 0 && s.recLevel[i] < 200; i-- {
		n++
	}
	return time.Duration(n) * 20 * time.Millisecond
}

// TrimTail cuts off silence and the key tone at the end of a recording.
func TrimTail(a Audio, cut time.Duration) Audio {
	n := int(cut * Rate / time.Second)
	if len(a) <= n {
		return Audio{}
	}
	return a[:len(a)-n]
}
