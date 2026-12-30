package media

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	pionrtp "github.com/pion/rtp"
)

// Recorder writes the two directions of a call into a stereo WAV file
// (16 kHz, 16 bit; channel 0 = left, channel 1 = right).
//
// Each channel is decoded on the fly and written at the position given by
// the RTP timestamps into a temporary file, so gaps (packet loss, silence
// suppression, pauses) become silence and both channels stay aligned. Close
// interleaves both channels into the final file.
type Recorder struct {
	mu     sync.Mutex
	path   string
	start  time.Time
	tmp    [2]*os.File
	ch     [2]recChannel
	paused bool
	done   bool
	max    int64 // maximum length in samples
}

type recChannel struct {
	dec     map[uint8]Codec
	have    bool
	ssrc    uint32
	baseTS  uint32
	basePos int64
	end     int64 // samples written
	buf     []byte
}

// MaxRecording limits the length of one recording.
const MaxRecording = 8 * time.Hour

// NewRecorder starts a recording that Close writes to path.
func NewRecorder(path string) (*Recorder, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	r := &Recorder{path: path, start: time.Now(), max: int64(MaxRecording / time.Second * Rate)}
	for i, suffix := range []string{".l.tmp", ".r.tmp"} {
		f, err := os.OpenFile(path+suffix, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o640)
		if err != nil {
			r.Abort()
			return nil, err
		}
		r.tmp[i] = f
		r.ch[i].dec = map[uint8]Codec{}
	}
	return r, nil
}

// decoderFor returns the decoder for a static payload type (G.711, G.722).
func (c *recChannel) decoderFor(pt uint8) Codec {
	if d, ok := c.dec[pt]; ok {
		return d
	}
	var d Codec
	switch pt {
	case 0:
		d = NewCodec("pcmu", pt)
	case 8:
		d = NewCodec("pcma", pt)
	case 9:
		d = NewCodec("g722", pt)
	}
	c.dec[pt] = d
	return d
}

// Write takes an RTP packet of one direction (ch 0 or 1). Packets of other
// codecs (telephone-event, comfort noise, ...) are ignored.
func (r *Recorder) Write(ch int, pkt []byte) {
	var p pionrtp.Packet
	if p.Unmarshal(pkt) != nil || len(p.Payload) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.paused || ch < 0 || ch > 1 {
		return
	}
	c := &r.ch[ch]
	dec := c.decoderFor(p.PayloadType)
	if dec == nil {
		return
	}
	pcm := dec.Decode(p.Payload)
	if len(pcm) == 0 {
		return
	}
	wall := int64(time.Since(r.start) * Rate / time.Second)
	pos := c.basePos + int64(int32(p.Timestamp-c.baseTS))*2 // 8 kHz clock, 16 kHz samples
	// new stream (transfer) or a jump: align with the wall clock again
	if !c.have || p.SSRC != c.ssrc || pos < wall-Rate || pos > wall+Rate {
		c.have, c.ssrc, c.baseTS, c.basePos = true, p.SSRC, p.Timestamp, wall
		pos = wall
	}
	if pos < 0 || pos+int64(len(pcm)) > r.max {
		return
	}
	if cap(c.buf) < len(pcm)*2 {
		c.buf = make([]byte, len(pcm)*2)
	}
	b := c.buf[:len(pcm)*2]
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	if _, err := r.tmp[ch].WriteAt(b, pos*2); err != nil {
		return
	}
	if e := pos + int64(len(pcm)); e > c.end {
		c.end = e
	}
}

// SetPaused pauses or resumes; a pause becomes silence in the file.
func (r *Recorder) SetPaused(p bool) {
	r.mu.Lock()
	r.paused = p
	r.mu.Unlock()
}

// Paused reports whether the recording is paused.
func (r *Recorder) Paused() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.paused
}

// ErrEmptyRecording: nothing was recorded.
var ErrEmptyRecording = errors.New("empty recording")

// Close finishes the recording and writes the WAV file. It returns the length.
func (r *Recorder) Close() (time.Duration, error) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return 0, ErrEmptyRecording
	}
	r.done = true
	n := max(r.ch[0].end, r.ch[1].end)
	r.mu.Unlock()
	defer r.cleanup()
	if n == 0 {
		return 0, ErrEmptyRecording
	}
	if err := r.writeWAV(n); err != nil {
		_ = os.Remove(r.path)
		return 0, err
	}
	return time.Duration(n) * time.Second / Rate, nil
}

// Abort discards the recording.
func (r *Recorder) Abort() {
	r.mu.Lock()
	r.done = true
	r.mu.Unlock()
	r.cleanup()
}

func (r *Recorder) cleanup() {
	for i, f := range r.tmp {
		if f != nil {
			name := f.Name()
			f.Close()
			_ = os.Remove(name)
			r.tmp[i] = nil
		}
	}
}

func (r *Recorder) writeWAV(n int64) error {
	part := r.path + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 64<<10)
	size := uint32(n * 4)
	w.WriteString("RIFF")
	_ = binary.Write(w, binary.LittleEndian, 36+size)
	w.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(2), uint32(Rate), uint32(Rate * 4), uint16(4), uint16(16)} {
		_ = binary.Write(w, binary.LittleEndian, v)
	}
	w.WriteString("data")
	_ = binary.Write(w, binary.LittleEndian, size)
	const chunk = Rate // one second
	l, rr := make([]byte, chunk*2), make([]byte, chunk*2)
	out := make([]byte, chunk*4)
	for off := int64(0); off < n; off += chunk {
		k := min(chunk, n-off)
		for i, buf := range [][]byte{l, rr} {
			b := buf[:k*2]
			m, err := r.tmp[i].ReadAt(b, off*2)
			if err != nil && !errors.Is(err, io.EOF) {
				f.Close()
				return err
			}
			clear(b[m:])
		}
		for i := int64(0); i < k; i++ {
			copy(out[4*i:], l[2*i:2*i+2])
			copy(out[4*i+2:], rr[2*i:2*i+2])
		}
		if _, err := w.Write(out[:k*4]); err != nil {
			f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(part, r.path)
}
