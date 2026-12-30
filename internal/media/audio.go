package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/hajimehoshi/go-mp3"
)

// Audio is PCM at 16 kHz, 16 bit, mono.
type Audio []int16

// Duration returns the length.
func (a Audio) Duration() time.Duration {
	return time.Duration(len(a)) * time.Second / Rate
}

// ErrFormat: the file is not a supported audio format.
var ErrFormat = errors.New("unknown audio format (allowed: wav, mp3)")

// Decode detects WAV or MP3 from the content and converts to 16 kHz mono.
func Decode(data []byte) (Audio, error) {
	switch {
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return decodeWAV(data)
	case len(data) > 3 && (string(data[:3]) == "ID3" || (data[0] == 0xFF && data[1]&0xE0 == 0xE0)):
		return decodeMP3(data)
	}
	return nil, ErrFormat
}

func decodeWAV(data []byte) (Audio, error) {
	r := bytes.NewReader(data[12:])
	var format, channels, bits uint16
	var rate uint32
	var pcm []byte
	for {
		var id [4]byte
		var size uint32
		if _, err := io.ReadFull(r, id[:]); err != nil {
			break
		}
		if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
			break
		}
		chunk := make([]byte, size)
		n, _ := io.ReadFull(r, chunk)
		chunk = chunk[:n]
		if size%2 == 1 {
			_, _ = r.ReadByte()
		}
		switch string(id[:]) {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, ErrFormat
			}
			format = binary.LittleEndian.Uint16(chunk[0:])
			channels = binary.LittleEndian.Uint16(chunk[2:])
			rate = binary.LittleEndian.Uint32(chunk[4:])
			bits = binary.LittleEndian.Uint16(chunk[14:])
			if format == 0xFFFE && len(chunk) >= 26 { // WAVE_FORMAT_EXTENSIBLE
				format = binary.LittleEndian.Uint16(chunk[24:])
			}
		case "data":
			pcm = chunk
		}
	}
	if channels == 0 || rate == 0 || pcm == nil {
		return nil, ErrFormat
	}
	var mono []float64
	ch := int(channels)
	switch {
	case format == 1 && bits == 16:
		n := len(pcm) / 2 / ch
		mono = make([]float64, n)
		for i := 0; i < n; i++ {
			var sum float64
			for c := 0; c < ch; c++ {
				sum += float64(int16(binary.LittleEndian.Uint16(pcm[(i*ch+c)*2:])))
			}
			mono[i] = sum / float64(ch)
		}
	case format == 1 && bits == 8:
		n := len(pcm) / ch
		mono = make([]float64, n)
		for i := 0; i < n; i++ {
			var sum float64
			for c := 0; c < ch; c++ {
				sum += (float64(pcm[i*ch+c]) - 128) * 256
			}
			mono[i] = sum / float64(ch)
		}
	case format == 1 && (bits == 24 || bits == 32):
		bps := int(bits / 8)
		n := len(pcm) / bps / ch
		mono = make([]float64, n)
		for i := 0; i < n; i++ {
			var sum float64
			for c := 0; c < ch; c++ {
				off := (i*ch + c) * bps
				// the upper 16 bits are enough
				sum += float64(int16(binary.LittleEndian.Uint16(pcm[off+bps-2:])))
			}
			mono[i] = sum / float64(ch)
		}
	case format == 3 && bits == 32: // float
		n := len(pcm) / 4 / ch
		mono = make([]float64, n)
		for i := 0; i < n; i++ {
			var sum float64
			for c := 0; c < ch; c++ {
				sum += float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[(i*ch+c)*4:]))) * 32767
			}
			mono[i] = sum / float64(ch)
		}
	case (format == 6 || format == 7) && bits == 8: // A-law / µ-law
		n := len(pcm) / ch
		mono = make([]float64, n)
		for i := 0; i < n; i++ {
			var sum float64
			for c := 0; c < ch; c++ {
				if format == 6 {
					sum += float64(aLawToLinear(pcm[i*ch+c]))
				} else {
					sum += float64(uLawToLinear(pcm[i*ch+c]))
				}
			}
			mono[i] = sum / float64(ch)
		}
	default:
		return nil, fmt.Errorf("wav format %d with %d bits is not supported", format, bits)
	}
	return resample(mono, int(rate)), nil
}

func decodeMP3(data []byte) (Audio, error) {
	d, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	raw, err := io.ReadAll(d)
	if err != nil && len(raw) == 0 {
		return nil, ErrFormat
	}
	n := len(raw) / 4 // 16 bit stereo
	mono := make([]float64, n)
	for i := 0; i < n; i++ {
		l := int16(binary.LittleEndian.Uint16(raw[i*4:]))
		r := int16(binary.LittleEndian.Uint16(raw[i*4+2:]))
		mono[i] = (float64(l) + float64(r)) / 2
	}
	return resample(mono, d.SampleRate()), nil
}

// resample converts to 16 kHz (when downsampling with a simple
// averaging low-pass, otherwise linear interpolation).
func resample(in []float64, rate int) Audio {
	if rate == Rate {
		out := make(Audio, len(in))
		for i, v := range in {
			out[i] = clip(v)
		}
		return out
	}
	ratio := float64(rate) / Rate
	n := int(float64(len(in)) / ratio)
	out := make(Audio, n)
	for i := 0; i < n; i++ {
		pos := float64(i) * ratio
		if ratio > 1 {
			// average over the window
			a, b := int(pos), int(pos+ratio)
			if b > len(in) {
				b = len(in)
			}
			var sum float64
			for j := a; j < b; j++ {
				sum += in[j]
			}
			if b > a {
				out[i] = clip(sum / float64(b-a))
			}
			continue
		}
		j := int(pos)
		f := pos - float64(j)
		v := in[j]
		if j+1 < len(in) {
			v = v*(1-f) + in[j+1]*f
		}
		out[i] = clip(v)
	}
	return out
}

func clip(v float64) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// EncodeWAV writes audio as WAV (16 kHz, 16 bit, mono).
func EncodeWAV(a Audio) []byte {
	var b bytes.Buffer
	size := len(a) * 2
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+size))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(Rate), uint32(Rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(size))
	_ = binary.Write(&b, binary.LittleEndian, []int16(a))
	return b.Bytes()
}

// Normalize raises quiet recordings to a comfortable volume.
func Normalize(a Audio) Audio {
	var peak int32
	for _, v := range a {
		x := int32(v)
		if x < 0 {
			x = -x
		}
		peak = max(peak, x)
	}
	if peak == 0 || peak > 16000 {
		return a
	}
	g := math.Min(16000/float64(peak), 8)
	out := make(Audio, len(a))
	for i, v := range a {
		out[i] = clip(float64(v) * g)
	}
	return out
}

// Silence returns silence of the given duration.
func Silence(d time.Duration) Audio {
	return make(Audio, int(d*Rate/time.Second))
}

// Tone generates a sine tone (with soft fade in and out).
func Tone(freq float64, d time.Duration, amp float64) Audio {
	n := int(d * Rate / time.Second)
	out := make(Audio, n)
	fade := min(n/2, Rate/100)
	for i := range out {
		v := math.Sin(2*math.Pi*freq*float64(i)/Rate) * amp * 32767
		if i < fade {
			v *= float64(i) / float64(fade)
		} else if n-i < fade {
			v *= float64(n-i) / float64(fade)
		}
		out[i] = clip(v)
	}
	return out
}

// Beep is the tone before a recording.
func Beep() Audio { return Tone(1000, 400*time.Millisecond, 0.3) }

// Concat joins audio pieces.
func Concat(parts ...Audio) Audio {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make(Audio, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// DefaultMusic generates the built-in hold music: a calm, public domain
// melody with soft bell tones (generated in code, no licensing issues).
func DefaultMusic() Audio {
	// Pitches in Hz; 0 = rest. Chord progression C–Am–F–G, played as arpeggios.
	notes := [][]float64{
		{261.6, 329.6, 392.0, 523.3}, {220.0, 261.6, 329.6, 440.0},
		{174.6, 220.0, 261.6, 349.2}, {196.0, 246.9, 293.7, 392.0},
	}
	melody := []float64{659.3, 587.3, 523.3, 587.3, 523.3, 440.0, 392.0, 440.0, 523.3, 440.0, 349.2, 392.0, 493.9, 587.3, 523.3, 0}
	beat := Rate * 3 / 8 // 375 ms
	total := beat * 4 * len(notes) * 2
	mix := make([]float64, total)
	bell := func(at int, f, amp float64, length int) {
		for i := 0; i < length && at+i < total; i++ {
			t := float64(i) / Rate
			env := math.Exp(-3*t) * math.Min(1, float64(i)/80)
			v := math.Sin(2*math.Pi*f*t) + 0.3*math.Sin(2*math.Pi*2*f*t) + 0.1*math.Sin(2*math.Pi*3*f*t)
			mix[at+i] += v * env * amp
		}
	}
	pos := 0
	for rep := 0; rep < 2; rep++ {
		for ci, chord := range notes {
			for k := 0; k < 4; k++ {
				bell(pos+k*beat, chord[k%len(chord)]/2, 0.12, beat*3)
				if m := melody[(ci*4+k+rep*3)%len(melody)]; m > 0 && k%2 == 0 {
					bell(pos+k*beat, m, 0.10, beat*4)
				}
			}
			pos += beat * 4
		}
	}
	out := make(Audio, total)
	for i, v := range mix {
		out[i] = clip(v * 32767 * 0.8)
	}
	return out
}
