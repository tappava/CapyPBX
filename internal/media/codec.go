// Package media is the PBX's media engine: it plays prompts and
// music, records and detects key presses (DTMF per RFC 4733).
//
// Internally everything works at 16 kHz, 16 bit, mono (PCM). For the phone it is
// encoded as G.722 (wideband) or G.711 (A-law/µ-law, 8 kHz).
package media

// Rate is the internal sample rate.
const Rate = 16000

// FrameSamples is the number of samples in 20 ms at 16 kHz.
const FrameSamples = Rate / 50

// Codec encodes 20 ms blocks between PCM (16 kHz) and the RTP format.
// A codec has state (G.722) and belongs to exactly one stream.
type Codec interface {
	Name() string
	PayloadType() uint8
	// ClockRate is the RTP timestamp clock (G.722: 8000 despite 16 kHz audio).
	ClockRate() int
	Encode(pcm []int16) []byte
	Decode(payload []byte) []int16
}

// NewCodec returns a codec by name ("g722", "pcma", "pcmu").
// pt is the negotiated payload type.
func NewCodec(name string, pt uint8) Codec {
	switch name {
	case "g722":
		return &g722Codec{pt: pt, enc: newG722State(), dec: newG722State()}
	case "pcma":
		return &g711{name: name, pt: pt, alaw: true}
	case "pcmu":
		return &g711{name: name, pt: pt}
	}
	return nil
}

// Supported reports whether the media engine supports a codec.
func Supported(name string) bool {
	return name == "g722" || name == "pcma" || name == "pcmu"
}

type g722Codec struct {
	pt  uint8
	enc *g722State
	dec *g722State
}

func (c *g722Codec) Name() string       { return "g722" }
func (c *g722Codec) PayloadType() uint8 { return c.pt }
func (c *g722Codec) ClockRate() int     { return 8000 }
func (c *g722Codec) Encode(pcm []int16) []byte {
	out := make([]byte, len(pcm)/2)
	c.enc.encode(out, pcm)
	return out
}
func (c *g722Codec) Decode(p []byte) []int16 {
	out := make([]int16, len(p)*2)
	c.dec.decode(out, p)
	return out
}

type g711 struct {
	name string
	pt   uint8
	alaw bool
	last int16 // last sample when upsampling
}

func (c *g711) Name() string       { return c.name }
func (c *g711) PayloadType() uint8 { return c.pt }
func (c *g711) ClockRate() int     { return 8000 }

func (c *g711) Encode(pcm []int16) []byte {
	out := make([]byte, len(pcm)/2)
	for i := range out {
		// simple low-pass: average of two samples
		v := int16((int32(pcm[2*i]) + int32(pcm[2*i+1])) / 2)
		if c.alaw {
			out[i] = linearToALaw(v)
		} else {
			out[i] = linearToULaw(v)
		}
	}
	return out
}

func (c *g711) Decode(p []byte) []int16 {
	out := make([]int16, len(p)*2)
	for i, b := range p {
		var v int16
		if c.alaw {
			v = aLawToLinear(b)
		} else {
			v = uLawToLinear(b)
		}
		out[2*i] = int16((int32(c.last) + int32(v)) / 2)
		out[2*i+1] = v
		c.last = v
	}
	return out
}

// --- G.711 (ITU-T, classic implementation) ---

func linearToALaw(pcm int16) byte {
	v := int(pcm) >> 3 // 13 Bit
	mask := 0xD5
	if v < 0 {
		mask = 0x55
		v = -v - 1
	}
	segEnd := [8]int{0x1F, 0x3F, 0x7F, 0xFF, 0x1FF, 0x3FF, 0x7FF, 0xFFF}
	seg := 0
	for seg < 8 && v > segEnd[seg] {
		seg++
	}
	if seg >= 8 {
		return byte(0x7F ^ mask)
	}
	aval := seg << 4
	if seg < 2 {
		aval |= (v >> 1) & 0x0F
	} else {
		aval |= (v >> seg) & 0x0F
	}
	return byte(aval ^ mask)
}

func aLawToLinear(a byte) int16 {
	a ^= 0x55
	t := int(a&0x0F) << 4
	seg := int(a&0x70) >> 4
	switch seg {
	case 0:
		t += 8
	case 1:
		t += 0x108
	default:
		t += 0x108
		t <<= seg - 1
	}
	if a&0x80 != 0 {
		return int16(t)
	}
	return int16(-t)
}

const ulawBias = 0x84

func linearToULaw(pcm int16) byte {
	v := int(pcm) >> 2 // 14 Bit
	mask := 0xFF
	if v < 0 {
		v = -v
		mask = 0x7F
	}
	v += ulawBias >> 2
	if v > 0x1FFF {
		v = 0x1FFF
	}
	segEnd := [8]int{0x3F, 0x7F, 0xFF, 0x1FF, 0x3FF, 0x7FF, 0xFFF, 0x1FFF}
	seg := 0
	for seg < 8 && v > segEnd[seg] {
		seg++
	}
	uval := (seg << 4) | ((v >> (seg + 1)) & 0x0F)
	return byte(uval ^ mask)
}

func uLawToLinear(u byte) int16 {
	u = ^u
	t := (int(u&0x0F) << 3) + ulawBias
	t <<= (int(u) & 0x70) >> 4
	if u&0x80 != 0 {
		return int16(ulawBias - t)
	}
	return int16(t - ulawBias)
}
