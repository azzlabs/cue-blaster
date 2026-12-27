package dsp

import "math"

// CompParams are the parameters of a compressor (see
// specs/06-dynamics-and-leveling.md#per-cue-compressor).
type CompParams struct {
	ThresholdDB float64 // −60 … 0
	Ratio       float64 // 1 … 20 (20 = ∞)
	AttackMS    float64 // 0.1 … 200
	ReleaseMS   float64 // 10 … 2000
	KneeDB      float64 // 0 … 24
	MakeupDB    float64 // 0 … 24
}

// makeupSmoothMS is the time constant of makeup changes during
// playback (avoids clicks while dragging the slider).
const makeupSmoothMS = 20

// NeutralComp are parameters that do not change the signal: a compressor
// that is off sounds like this (the ongoing reduction releases without jumps).
var NeutralComp = CompParams{ThresholdDB: 0, Ratio: 1, AttackMS: 10, ReleaseMS: 150}

// MaxRatio is the ratio treated as ∞ (the compressor becomes a limiter).
const MaxRatio = 20.0

// Compressor is a stereo-linked feed-forward compressor: it detects the peak
// of the louder of L and R and applies the same reduction to both channels.
// The attack/release envelope works in the log domain on the gain
// reduction ("decoupled" detector, Giannoulis et al. 2012).
type Compressor struct {
	rate   float64
	thr    float64
	slope  float64 // 1/ratio − 1 (≤ 0)
	knee   float64
	makeup float64 // makeup target (dB)
	mkCur  float64 // current makeup, which follows the target in ~20 ms
	aMk    float64
	aAtk   float64
	aRel   float64

	gr    float64 // current reduction in dB (≤ 0)
	maxGR float64 // maximum reduction since the last read (≤ 0)
}

// NewCompressor creates a compressor at the given sample rate.
func NewCompressor(p CompParams, sampleRate int) *Compressor {
	c := &Compressor{rate: float64(sampleRate)}
	c.aMk = timeCoef(makeupSmoothMS, c.rate)
	c.SetParams(p)
	c.mkCur = c.makeup
	return c
}

// SetParams changes the parameters without resetting the state (it can be done
// during playback).
func (c *Compressor) SetParams(p CompParams) {
	c.thr = p.ThresholdDB
	r := max(p.Ratio, 1)
	if r >= MaxRatio {
		c.slope = -1
	} else {
		c.slope = 1/r - 1
	}
	c.knee = max(p.KneeDB, 0)
	c.makeup = p.MakeupDB
	c.aAtk = timeCoef(p.AttackMS, c.rate)
	c.aRel = timeCoef(p.ReleaseMS, c.rate)
}

func timeCoef(ms, rate float64) float64 {
	if ms <= 0 {
		return 0
	}
	return math.Exp(-1 / (ms / 1000 * rate))
}

// gainComputer returns the static reduction (dB, ≤ 0) for a level of x dB.
func (c *Compressor) gainComputer(x float64) float64 {
	d := x - c.thr
	switch {
	case 2*d < -c.knee:
		return 0
	case c.knee > 0 && 2*math.Abs(d) <= c.knee:
		k := d + c.knee/2
		return c.slope * k * k / (2 * c.knee)
	default:
		return c.slope * d
	}
}

// Process compresses a pair of samples.
func (c *Compressor) Process(l, r float32) (float32, float32) {
	a := math.Max(math.Abs(float64(l)), math.Abs(float64(r)))
	target := 0.0
	if a > 1e-6 { // below −120 dBFS the reduction is zero anyway
		target = c.gainComputer(20 * math.Log10(a))
	}
	if target < c.gr {
		c.gr = c.aAtk*c.gr + (1-c.aAtk)*target
	} else {
		c.gr = c.aRel*c.gr + (1-c.aRel)*target
	}
	if c.gr < c.maxGR {
		c.maxGR = c.gr
	}
	c.mkCur = c.makeup + c.aMk*(c.mkCur-c.makeup)
	g := float32(math.Pow(10, (c.gr+c.mkCur)/20))
	return l * g, r * g
}

// Idle reports whether the compressor does not change the signal (ratio 1, no
// reduction or makeup in progress): callers can skip it.
func (c *Compressor) Idle() bool {
	return c.slope == 0 && c.gr > -1e-4 && math.Abs(c.mkCur) < 1e-4 && c.makeup == 0
}

// Reduction returns the current reduction in dB (≥ 0).
func (c *Compressor) Reduction() float64 { return -c.gr }

// TakeMaxReduction returns the maximum reduction (dB, ≥ 0) since the last
// call and resets it.
func (c *Compressor) TakeMaxReduction() float64 {
	v := -c.maxGR
	c.maxGR = c.gr
	return v
}
