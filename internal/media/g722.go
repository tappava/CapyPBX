package media

// G.722 at 64 kbit/s (mode 1), written after ITU-T Recommendation G.722.
// Names in comments (QUANTL, LOGSCL, UPPOL2, ...) are the blocks of the
// Recommendation, the tables are the ones it lists.
//
// The signal is split into a low and a high band of 8 kHz each. Every band is
// coded as the difference to a prediction (ADPCM): 6 bits for the low band,
// 2 bits for the high band, together one byte per two samples.

// qmfTaps is the first half of the symmetric 24-tap QMF.
var qmfTaps = [12]int32{3, -11, -11, 53, 12, -156, 32, 362, -210, -805, 951, 3876}

var (
	// Low band: decision levels of the 60-level quantizer.
	lowLevels = [29]int32{
		35, 72, 110, 150, 190, 233, 276, 323, 370, 422,
		473, 530, 587, 650, 714, 786, 858, 940, 1023, 1121,
		1219, 1339, 1458, 1612, 1765, 1980, 2195, 2557, 2919,
	}
	// Magnitudes of the inverse quantizers, smallest first.
	lowOut6 = [30]int32{
		136, 432, 728, 1040, 1360, 1688, 2032, 2400, 2776, 3168,
		3576, 4008, 4464, 4944, 5456, 6000, 6576, 7192, 7856, 8576,
		9360, 10232, 11192, 12280, 13512, 14984, 16704, 19008, 21904, 24808,
	}
	lowOut4 = [8]int32{0, 1200, 2584, 4240, 6288, 8968, 12896, 20456}
	// Steps of the logarithmic scale factor, by magnitude.
	lowLogStep  = [8]int32{-60, -30, 58, 172, 334, 538, 1198, 3042}
	highOut     = [2]int32{1616, 7408}
	highLogStep = [2]int32{-214, 798}
	// 2048 * 2^(i/32), for the conversion from the logarithmic scale factor.
	expTable = [32]int32{
		2048, 2093, 2139, 2186, 2233, 2282, 2332, 2383,
		2435, 2489, 2543, 2599, 2656, 2714, 2774, 2834,
		2896, 2960, 3025, 3091, 3158, 3228, 3298, 3371,
		3444, 3520, 3597, 3676, 3756, 3838, 3922, 4008,
	}
)

// Tables indexed by code word, built once from the magnitudes above.
var (
	dequant6 [64]int32 // 6-bit low band code -> value for the output
	dequant4 [16]int32 // its upper 4 bits -> value for the prediction
	logStep4 [16]int32
)

func init() {
	// Low band codes: positive magnitudes 0..29 are 61..32, negative ones are
	// 63, 62 for the two smallest and 31..4 for the others. Codes 0..3 are
	// never sent; a decoder treats them like the smallest negative value.
	for m := int32(0); m < 30; m++ {
		dequant6[lowCode(m, false)] = lowOut6[m]
		dequant6[lowCode(m, true)] = -lowOut6[m]
	}
	for c := 0; c < 4; c++ {
		dequant6[c] = -lowOut6[0]
	}
	for m := 0; m < 8; m++ {
		dequant4[15-m] = lowOut4[m]
		logStep4[15-m] = lowLogStep[m]
		if m > 0 {
			dequant4[8-m] = -lowOut4[m]
			logStep4[8-m] = lowLogStep[m]
		}
	}
	logStep4[0] = lowLogStep[0]
}

// lowCode returns the 6-bit code word of a magnitude index (0..29).
func lowCode(m int32, negative bool) byte {
	switch {
	case !negative:
		return byte(61 - m)
	case m < 2:
		return byte(63 - m)
	default:
		return byte(33 - m)
	}
}

func clamp(v, lo, hi int32) int32 { return max(lo, min(v, hi)) }
func sat16(v int32) int32         { return clamp(v, -32768, 32767) }

// mulQ15 multiplies two Q15 numbers.
func mulQ15(a, b int32) int32 { return (a * b) >> 15 }

// towards returns step if a and b have the same sign, otherwise -step.
func towards(step, a, b int32) int32 {
	if (a < 0) == (b < 0) {
		return step
	}
	return -step
}

// adpcmBand is the adaptive state of one band. Encoder and decoder run the
// same code on it, so both always arrive at the same prediction.
type adpcmBand struct {
	step     int32    // quantizer scale factor
	logStep  int32    // the same, logarithmic
	pole     [2]int32 // second-order pole section
	zero     [6]int32 // sixth-order zero section
	diffs    [6]int32 // latest quantized differences
	recon    [2]int32 // latest reconstructed samples
	partial  [2]int32 // latest reconstructed samples without the pole part
	fromZero int32    // zero section's share of the prediction
	predict  int32
}

// rescale updates the scale factor (LOGSCL/SCALEL and LOGSCH/SCALEH).
func (b *adpcmBand) rescale(delta, limit, base int32) {
	b.logStep = clamp((b.logStep*127)>>7+delta, 0, limit)
	mantissa := expTable[(b.logStep>>6)&31]
	// logStep>>11 can be base+1 in the high band; the extra bit keeps the shift positive.
	b.step = ((mantissa << 1) >> (base + 1 - b.logStep>>11)) << 2
}

// update adapts the predictor to the quantized difference d and predicts the
// next sample.
func (b *adpcmBand) update(d int32) {
	recon := sat16(b.predict + d)    // RECONS
	partial := sat16(b.fromZero + d) // PARREC

	// UPPOL2 and UPPOL1: the limits keep the pole section stable.
	lean := min(-towards(sat16(b.pole[0]*4), partial, b.partial[0]), 32767)
	p2 := clamp(lean>>7+towards(128, partial, b.partial[1])+mulQ15(b.pole[1], 32512), -12288, 12288)
	bound := 15360 - p2
	p1 := clamp(towards(192, partial, b.partial[0])+mulQ15(b.pole[0], 32640), -bound, bound)
	b.pole = [2]int32{p1, p2}

	// UPZERO
	gain := int32(128)
	if d == 0 {
		gain = 0
	}
	for i := range b.zero {
		b.zero[i] = sat16(mulQ15(b.zero[i], 32640) + towards(gain, d, b.diffs[i]))
	}

	copy(b.diffs[1:], b.diffs[:5])
	b.diffs[0] = d
	b.recon = [2]int32{recon, b.recon[0]}
	b.partial = [2]int32{partial, b.partial[0]}

	// FILTEZ, FILTEP, PREDIC
	var z int32
	for i, c := range b.zero {
		z += mulQ15(c, sat16(2*b.diffs[i]))
	}
	b.fromZero = sat16(z)
	p := mulQ15(p1, sat16(2*b.recon[0])) + mulQ15(p2, sat16(2*b.recon[1]))
	b.predict = sat16(sat16(p) + b.fromZero)
}

// g722State is one direction of a stream: both bands and the QMF history.
type g722State struct {
	low, high adpcmBand
	history   [24]int32 // oldest first
}

func newG722State() *g722State {
	return &g722State{low: adpcmBand{step: 32}, high: adpcmBand{step: 8}}
}

// push appends two values to the QMF history and returns the filter sums over
// its even and odd positions.
func (s *g722State) push(a, b int32) (even, odd int32) {
	copy(s.history[:], s.history[2:])
	s.history[22], s.history[23] = a, b
	for i := 0; i < 12; i += 2 {
		even += s.history[i]*qmfTaps[i] + s.history[22-i]*qmfTaps[i+1]
		odd += s.history[i+1]*qmfTaps[i+1] + s.history[23-i]*qmfTaps[i]
	}
	return even, odd
}

// adaptLow and adaptHigh advance a band after a code word.
func (s *g722State) adaptLow(code byte) {
	c := code >> 2 // the two lowest bits do not take part in the prediction
	d := mulQ15(s.low.step, dequant4[c])
	s.low.rescale(logStep4[c], 18432, 8)
	s.low.update(d)
}

func (s *g722State) adaptHigh(code byte) {
	d := s.highDiff(code)
	s.high.rescale(highLogStep[^code&1], 22528, 10)
	s.high.update(d)
}

// highDiff dequantizes a 2-bit code: bit 1 set means positive, bit 0 clear
// means the larger magnitude.
func (s *g722State) highDiff(code byte) int32 {
	v := highOut[^code&1]
	if code&2 == 0 {
		v = -v
	}
	return mulQ15(s.high.step, v)
}

// encode codes pairs of 16 kHz samples, one byte per pair.
func (s *g722State) encode(dst []byte, pcm []int16) {
	for i := range dst {
		even, odd := s.push(int32(pcm[2*i]), int32(pcm[2*i+1]))
		low, high := (odd+even)>>14, (odd-even)>>14

		// QUANTL
		diff := sat16(low - s.low.predict)
		mag := diff
		if diff < 0 {
			mag = -(diff + 1)
		}
		m := int32(0)
		for m < int32(len(lowLevels)) && mag >= (lowLevels[m]*s.low.step)>>12 {
			m++
		}
		lc := lowCode(m, diff < 0)

		// QUANTH
		diff = sat16(high - s.high.predict)
		hc := byte(3)
		mag = diff
		if diff < 0 {
			hc, mag = 1, -(diff + 1)
		}
		if mag >= (564*s.high.step)>>12 {
			hc--
		}

		s.adaptLow(lc)
		s.adaptHigh(hc)
		dst[i] = hc<<6 | lc
	}
}

// decode is the reverse of encode: two samples per byte.
func (s *g722State) decode(dst []int16, data []byte) {
	for i, c := range data {
		lc, hc := c&63, c>>6
		low := clamp(s.low.predict+mulQ15(s.low.step, dequant6[lc]), -16384, 16383)
		high := clamp(s.high.predict+s.highDiff(hc), -16384, 16383)
		s.adaptLow(lc)
		s.adaptHigh(hc)
		even, odd := s.push(low+high, low-high)
		dst[2*i] = int16(sat16(odd >> 11))
		dst[2*i+1] = int16(sat16(even >> 11))
	}
}
