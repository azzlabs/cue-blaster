package dsp

import "math"

// Master limiter parameters (see specs/06-dynamics-and-leveling.md#master-limiter).
const (
	LimiterCeilingDB   = -1.0
	LimiterLookaheadMS = 1.5
	LimiterReleaseMS   = 50.0
)

// Limiter is a stereo lookahead limiter on the sample peak: no
// output sample exceeds the ceiling. The audio is delayed by L frames
// (lookahead); the gain required by each sample is held at the minimum
// for L+1 frames, released with a time constant and averaged over L+1 frames,
// so it drops gradually and reaches the required value exactly
// when the sample comes out.
//
// The delay is always there, even when off: turning it on and off does not shift
// the audio in time (when off the gain goes back to 1 with the release).
type Limiter struct {
	ceiling float64
	aRel    float64
	n       int // L+1

	delay []float32 // L interleaved frames
	dIdx  int

	req  []float64 // required gains (L+1)
	avg  []float64 // envelope to average (L+1)
	idx  int
	sum  float64
	env  float64
	maxR float64 // maximum reduction (linear, 1 − gain) since the last read

	enabled bool
}

// NewLimiter creates a limiter with the master parameters.
func NewLimiter(sampleRate int) *Limiter {
	look := max(int(LimiterLookaheadMS/1000*float64(sampleRate)+0.5), 1)
	l := &Limiter{
		ceiling: DBToLinear(LimiterCeilingDB),
		aRel:    timeCoef(LimiterReleaseMS, float64(sampleRate)),
		n:       look + 1,
		delay:   make([]float32, look*2),
		req:     make([]float64, look+1),
		avg:     make([]float64, look+1),
		env:     1,
		enabled: true,
	}
	for i := range l.n {
		l.req[i], l.avg[i] = 1, 1
	}
	l.sum = float64(l.n)
	return l
}

// SetEnabled turns the limiter on or off (from the audio thread only).
func (l *Limiter) SetEnabled(on bool) { l.enabled = on }

// Latency returns the introduced delay, in frames.
func (l *Limiter) Latency() int { return l.n - 1 }

// Process limits buf (interleaved stereo) in place.
func (l *Limiter) Process(buf []float32) {
	for i := 0; i+1 < len(buf); i += 2 {
		in0, in1 := buf[i], buf[i+1]

		// Gain required by this sample.
		g := 1.0
		if l.enabled {
			if a := math.Max(math.Abs(float64(in0)), math.Abs(float64(in1))); a > l.ceiling {
				g = l.ceiling / a
			}
		}
		l.req[l.idx] = g

		// Minimum over the last L+1 required gains.
		hold := 1.0
		for _, v := range l.req {
			hold = math.Min(hold, v)
		}
		// Instant attack, exponential release: the envelope never exceeds hold.
		if hold < l.env {
			l.env = hold
		} else {
			l.env = hold - l.aRel*(hold-l.env)
		}
		// Moving average over L+1 frames.
		l.sum += l.env - l.avg[l.idx]
		l.avg[l.idx] = l.env
		l.idx++
		if l.idx == l.n {
			l.idx = 0
			l.sum = 0 // exact recomputation at every wrap: no drift
			for _, v := range l.avg {
				l.sum += v
			}
		}
		gain := l.sum / float64(l.n)
		if r := 1 - gain; r > l.maxR {
			l.maxR = r
		}

		// Output: the sample that entered L frames ago.
		out0, out1 := l.delay[l.dIdx], l.delay[l.dIdx+1]
		l.delay[l.dIdx], l.delay[l.dIdx+1] = in0, in1
		l.dIdx += 2
		if l.dIdx == len(l.delay) {
			l.dIdx = 0
		}
		buf[i] = float32(float64(out0) * gain)
		buf[i+1] = float32(float64(out1) * gain)
	}
}

// TakeMaxReduction returns the maximum reduction in dB (≥ 0) since the last
// call and resets it.
func (l *Limiter) TakeMaxReduction() float64 {
	r := l.maxR
	l.maxR = 0
	if r <= 0 {
		return 0
	}
	return -LinearToDB(1 - r)
}
