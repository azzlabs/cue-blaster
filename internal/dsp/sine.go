package dsp

import "math"

// Sine is a continuous-phase sine oscillator.
type Sine struct {
	phase float64
	inc   float64
}

// NewSine creates an oscillator at frequency freq (Hz) for the sample
// rate sampleRate.
func NewSine(freq float64, sampleRate int) *Sine {
	return &Sine{inc: 2 * math.Pi * freq / float64(sampleRate)}
}

// Next returns the next sample, in [-1, 1].
func (s *Sine) Next() float64 {
	v := math.Sin(s.phase)
	s.phase += s.inc
	if s.phase >= 2*math.Pi {
		s.phase -= 2 * math.Pi
	}
	return v
}
