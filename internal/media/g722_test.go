package media

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// g722Signals are deterministic test signals (integer arithmetic only).
func g722Signals() map[string][]int16 {
	const n = 32000
	out := map[string][]int16{}
	seed := uint32(1)
	next := func() int32 {
		seed = seed*1664525 + 1013904223
		return int32(int16(seed >> 16))
	}
	noise, quiet, bursts, saw := make([]int16, n), make([]int16, n), make([]int16, n), make([]int16, n)
	for i := range noise {
		noise[i] = int16(next() / 3)
		quiet[i] = int16(next() / 400)
		if i/1000%2 == 1 {
			bursts[i] = int16(next() / 4)
		}
		saw[i] = int16(i * (1 + i/2000) * 40 % 20000)
	}
	out["noise"], out["quiet"], out["bursts"], out["saw"] = noise, quiet, bursts, saw
	return out
}

// TestG722Reference pins the exact bits. The values were checked against an
// independent G.722 implementation, so a change here breaks calls with phones.
func TestG722Reference(t *testing.T) {
	want := map[string][2]string{
		"bursts": {"743fc064c6057a7f", "8dca81fbbeadd02e"},
		"noise":  {"55c194e25ce95a0d", "c7faaf5ffe5aab17"},
		"quiet":  {"0381a26cb43cbcbf", "d1496f0e80a3351c"},
		"saw":    {"201a8f93fcc91514", "c1f6e3ea765c446c"},
	}
	for name, pcm := range g722Signals() {
		code := NewCodec("g722", 9).Encode(pcm)
		dec := NewCodec("g722", 9).Decode(code)
		raw := make([]byte, 2*len(dec))
		for i, v := range dec {
			binary.LittleEndian.PutUint16(raw[2*i:], uint16(v))
		}
		c, d := sha256.Sum256(code), sha256.Sum256(raw)
		got := [2]string{hex.EncodeToString(c[:8]), hex.EncodeToString(d[:8])}
		if got != want[name] {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Overdriven input must be limited, not wrap around to the opposite sign.
func TestG722Limits(t *testing.T) {
	pcm := make([]int16, 3200)
	for i := range pcm {
		pcm[i] = 32767
		if i/40%2 == 1 {
			pcm[i] = -32768
		}
	}
	dec := NewCodec("g722", 9).Decode(NewCodec("g722", 9).Encode(pcm))
	// 22 samples of filter delay; look at the middle of each half wave.
	for i := 440; i+22 < len(pcm); i += 40 {
		if a, b := pcm[i-20], dec[i-20+22]; (a < 0) != (b < 0) {
			t.Fatalf("sample %d: sent %d, got %d", i, a, b)
		}
	}
}

// Every byte sequence must decode without a panic, also codes no encoder sends.
func TestG722AnyInput(t *testing.T) {
	data := make([]byte, 1<<16)
	seed := uint32(7)
	for i := range data {
		seed = seed*1664525 + 1013904223
		data[i] = byte(seed >> 24)
	}
	if n := len(NewCodec("g722", 9).Decode(data)); n != 2*len(data) {
		t.Fatalf("length %d", n)
	}
}
