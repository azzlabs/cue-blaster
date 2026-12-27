package engine

import (
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// Tone is a test source: a sine that turns on and off with a
// short ramp, to check the device without clicks.
type Tone struct {
	sine     *dsp.Sine
	level    float64
	rampLen  int
	enabled  atomic.Bool
	ramp     dsp.Ramp // audio thread only
	lastWant bool     // audio thread only
}

// NewTone creates a tone at frequency freq (Hz) and level levelDB (dBFS).
func NewTone(freq float64, levelDB float64, sampleRate int) *Tone {
	return &Tone{
		sine:    dsp.NewSine(freq, sampleRate),
		level:   dsp.DBToLinear(levelDB),
		rampLen: sampleRate / 50, // 20 ms
		ramp:    dsp.NewRamp(0),
	}
}

// SetEnabled turns the tone on or off. Safe from any goroutine.
func (t *Tone) SetEnabled(on bool) { t.enabled.Store(on) }

// Enabled reports whether the tone is on.
func (t *Tone) Enabled() bool { return t.enabled.Load() }

// Render implements Renderer.
func (t *Tone) Render(buf []float32) {
	if want := t.enabled.Load(); want != t.lastWant {
		t.lastWant = want
		target := 0.0
		if want {
			target = t.level
		}
		t.ramp.Set(target, t.rampLen)
	}
	if t.ramp.Done() && t.ramp.Value() == 0 {
		clear(buf)
		return
	}
	for i := 0; i+Channels <= len(buf); i += Channels {
		v := float32(t.sine.Next() * t.ramp.Next())
		for c := range Channels {
			buf[i+c] = v
		}
	}
}
