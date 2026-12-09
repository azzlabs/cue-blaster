package engine

import (
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// Tone è una sorgente di prova: sinusoide che si accende e spegne con una
// breve rampa, per verificare il dispositivo senza click.
type Tone struct {
	sine     *dsp.Sine
	level    float64
	rampLen  int
	enabled  atomic.Bool
	ramp     dsp.Ramp // solo thread audio
	lastWant bool     // solo thread audio
}

// NewTone crea un tono alla frequenza freq (Hz) e al livello levelDB (dBFS).
func NewTone(freq float64, levelDB float64, sampleRate int) *Tone {
	return &Tone{
		sine:    dsp.NewSine(freq, sampleRate),
		level:   dsp.DBToLinear(levelDB),
		rampLen: sampleRate / 50, // 20 ms
		ramp:    dsp.NewRamp(0),
	}
}

// SetEnabled accende o spegne il tono. Sicuro da qualsiasi goroutine.
func (t *Tone) SetEnabled(on bool) { t.enabled.Store(on) }

// Enabled indica se il tono è acceso.
func (t *Tone) Enabled() bool { return t.enabled.Load() }

// Render implementa Renderer.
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
