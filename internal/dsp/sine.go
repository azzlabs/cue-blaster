package dsp

import "math"

// Sine è un oscillatore sinusoidale a fase continua.
type Sine struct {
	phase float64
	inc   float64
}

// NewSine crea un oscillatore alla frequenza freq (Hz) per la frequenza di
// campionamento sampleRate.
func NewSine(freq float64, sampleRate int) *Sine {
	return &Sine{inc: 2 * math.Pi * freq / float64(sampleRate)}
}

// Next restituisce il campione successivo, in [-1, 1].
func (s *Sine) Next() float64 {
	v := math.Sin(s.phase)
	s.phase += s.inc
	if s.phase >= 2*math.Pi {
		s.phase -= 2 * math.Pi
	}
	return v
}
