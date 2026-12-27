package loudness

import "math"

// tapsPerPhase is the length of each phase of the interpolation filter
// (BS.1770-4 Annex 2 uses 12; a few more make the passband flat
// up to ~18 kHz at 48 kHz).
const tapsPerPhase = 16

// truePeak estimates the peak of the reconstructed signal by oversampling (4× below
// 96 kHz, 2× below 192 kHz) with a polyphase filter.
type truePeak struct {
	factor int
	phases [][tapsPerPhase]float64
	hist   [channels][tapsPerPhase]float64 // last samples, the most recent in hist[ch][pos]
	pos    int
	max    float64 // maximum absolute value (linear)
}

func newTruePeak(rate int) *truePeak {
	factor := 4
	switch {
	case rate >= 192000:
		factor = 1
	case rate >= 96000:
		factor = 2
	}
	t := &truePeak{factor: factor, phases: make([][tapsPerPhase]float64, factor)}
	if factor == 1 {
		return t
	}
	// Prototype: sinc cut at the original Nyquist, Kaiser window.
	n := factor * tapsPerPhase
	center := float64(n-1) / 2
	const beta = 6.0
	for i := range n {
		x := (float64(i) - center) / float64(factor)
		s := 1.0
		if x != 0 {
			s = math.Sin(math.Pi*x) / (math.Pi * x)
		}
		r := 2*float64(i)/float64(n-1) - 1
		w := bessel0(beta*math.Sqrt(max(1-r*r, 0))) / bessel0(beta)
		t.phases[i%factor][i/factor] = s * w
	}
	for p := range t.phases { // each phase with unity gain at DC
		sum := 0.0
		for _, v := range t.phases[p] {
			sum += v
		}
		for j := range t.phases[p] {
			t.phases[p][j] /= sum
		}
	}
	return t
}

// bessel0 is the zeroth-order modified Bessel function (for the window).
func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 50; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
		if term < 1e-12*sum {
			break
		}
	}
	return sum
}

func (t *truePeak) write(buf []float32) {
	frames := len(buf) / channels
	for i := range frames {
		t.pos = (t.pos + 1) % tapsPerPhase
		for ch := range channels {
			x := float64(buf[i*channels+ch])
			t.max = max(t.max, math.Abs(x))
			h := &t.hist[ch]
			h[t.pos] = x
			if t.factor == 1 {
				continue
			}
			for p := range t.phases {
				c := &t.phases[p]
				y, k := 0.0, t.pos
				for j := range tapsPerPhase {
					y += c[j] * h[k]
					if k--; k < 0 {
						k = tapsPerPhase - 1
					}
				}
				t.max = max(t.max, math.Abs(y))
			}
		}
	}
}
