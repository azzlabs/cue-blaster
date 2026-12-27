package dsp

import "math"

// 10 octave-band graphic EQ (see specs/06-dynamics-and-leveling.md#graphic-eq).

// EQBands are the center frequencies of the bands (ISO, octaves).
var EQBands = [EQBandCount]float64{31.5, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// EQBandCount is the number of bands.
const EQBandCount = 10

// EQMaxDB is the maximum (and, with a minus sign, minimum) gain of a band.
const EQMaxDB = 12.0

// eqQ is the quality factor of the bands: one octave wide.
const eqQ = math.Sqrt2

// EQGains are the band gains in dB.
type EQGains [EQBandCount]float64

// Flat reports whether all bands are at 0 dB.
func (g EQGains) Flat() bool { return g == EQGains{} }

type biquad struct {
	b0, b1, b2, a1, a2 float64 // normalized (a0 = 1)
	on                 bool
}

// peaking computes a peaking filter (Audio EQ Cookbook, R. Bristow-Johnson).
func peaking(f, gainDB, rate float64) biquad {
	if gainDB == 0 || f >= 0.45*rate {
		return biquad{}
	}
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * f / rate
	alpha := math.Sin(w0) / (2 * eqQ)
	cw := math.Cos(w0)
	a0 := 1 + alpha/a
	return biquad{
		b0: (1 + alpha*a) / a0, b1: -2 * cw / a0, b2: (1 - alpha*a) / a0,
		a1: -2 * cw / a0, a2: (1 - alpha/a) / a0, on: true,
	}
}

// response returns the (linear) magnitude of the filter at frequency f.
func (q biquad) response(f, rate float64) float64 {
	if !q.on {
		return 1
	}
	w := 2 * math.Pi * f / rate
	// H(z) with z = e^{jw}: numerator and denominator as complex numbers.
	c1, s1 := math.Cos(w), math.Sin(w)
	c2, s2 := math.Cos(2*w), math.Sin(2*w)
	nr, ni := q.b0+q.b1*c1+q.b2*c2, -(q.b1*s1 + q.b2*s2)
	dr, di := 1+q.a1*c1+q.a2*c2, -(q.a1*s1 + q.a2*s2)
	return math.Sqrt((nr*nr + ni*ni) / (dr*dr + di*di))
}

// EQ is the stereo graphic EQ of a voice. Direct form I: changing the
// coefficients during playback does not make the filter unstable.
type EQ struct {
	rate  float64
	bands [EQBandCount]biquad
	// state per band and channel: x1, x2, y1, y2
	st   [EQBandCount][2][4]float64
	flat bool
}

// NewEQ creates an EQ at the given sample rate.
func NewEQ(g EQGains, sampleRate int) *EQ {
	e := &EQ{rate: float64(sampleRate)}
	e.SetGains(g)
	return e
}

// SetGains changes the band gains (during playback too).
func (e *EQ) SetGains(g EQGains) {
	for i, f := range EQBands {
		q := peaking(f, max(-EQMaxDB, min(EQMaxDB, g[i])), e.rate)
		if !q.on {
			e.st[i] = [2][4]float64{}
		}
		e.bands[i] = q
	}
	e.flat = g.Flat()
}

// Idle reports whether the EQ is flat (callers can skip it).
func (e *EQ) Idle() bool { return e.flat }

// Process equalizes a pair of samples.
func (e *EQ) Process(l, r float32) (float32, float32) {
	x := [2]float64{float64(l), float64(r)}
	for i := range e.bands {
		q := &e.bands[i]
		if !q.on {
			continue
		}
		for c := range 2 {
			s := &e.st[i][c]
			y := q.b0*x[c] + q.b1*s[0] + q.b2*s[1] - q.a1*s[2] - q.a2*s[3]
			if math.Abs(y) < 1e-25 { // no denormal numbers on the tails
				y = 0
			}
			s[1], s[0] = s[0], x[c]
			s[3], s[2] = s[2], y
			x[c] = y
		}
	}
	return float32(x[0]), float32(x[1])
}

// EQResponseDB returns the response (dB) of the EQ with gains g at
// frequency f (for the interface graph).
func EQResponseDB(g EQGains, f float64) float64 {
	const rate = 48000
	m := 1.0
	for i, fc := range EQBands {
		m *= peaking(fc, max(-EQMaxDB, min(EQMaxDB, g[i])), rate).response(f, rate)
	}
	return 20 * math.Log10(m)
}

// CompCurveDB returns the static output (dB) of compressor p for an
// input of x dB, makeup included (for the interface graph).
func CompCurveDB(p CompParams, x float64) float64 {
	c := NewCompressor(p, 48000)
	return x + c.gainComputer(x) + p.MakeupDB
}
