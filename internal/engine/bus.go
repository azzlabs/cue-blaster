// Package engine contains the audio engine: devices, outputs, mixer and voices.
// It knows nothing about the show or the interface: it only receives numeric parameters.
package engine

import (
	"math"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// Channels is the number of output channels of the engine (stereo).
const Channels = 2

// masterRampSeconds is the duration of the ramp applied to master volume changes.
const masterRampSeconds = 0.05

// Renderer produces audio for an output. Render is called by the audio thread:
// it must fill all of buf (interleaved samples, Channels channels) without
// allocating, without blocking and without doing I/O.
type Renderer interface {
	Render(buf []float32)
}

// Bus is the final part of an output: it calls the renderer, applies the master
// volume with a ramp, the limiter (if on) and the final clip at ±1 (see
// specs/03-audio-engine.md#mixer). It does not depend on the device, so it is also
// used for offline rendering in tests.
type Bus struct {
	sampleRate int
	renderer   atomic.Pointer[rendererBox]

	masterDB atomic.Uint64 // float64 bits, written by any goroutine
	ramp     dsp.Ramp      // audio thread only
	lastDB   float64       // audio thread only

	peak atomic.Uint32 // float32 bits: peak since the last read (see TakePeak)

	limiter   *dsp.Limiter // audio thread only
	limiterOn atomic.Bool
	limitGR   atomic.Uint32 // float32 bits: maximum limiter reduction (dB) since the last read

	tap atomic.Pointer[Tap] // tap on the final mix (nil = none)
}

// SetTap connects (or, with nil, disconnects) the bus tap. Safe from
// any goroutine.
func (b *Bus) SetTap(t *Tap) { b.tap.Store(t) }

type rendererBox struct{ r Renderer }

// NewBus creates a bus at the given sample rate, with master volume at 0 dB.
func NewBus(sampleRate int) *Bus {
	b := &Bus{sampleRate: sampleRate, ramp: dsp.NewRamp(1), limiter: dsp.NewLimiter(sampleRate)}
	b.masterDB.Store(math.Float64bits(0))
	b.limiterOn.Store(true)
	return b
}

// SampleRate returns the bus sample rate.
func (b *Bus) SampleRate() int { return b.sampleRate }

// SetRenderer sets the bus audio source (nil = silence).
func (b *Bus) SetRenderer(r Renderer) {
	if r == nil {
		b.renderer.Store(nil)
		return
	}
	b.renderer.Store(&rendererBox{r: r})
}

// SetMasterDB sets the master volume in dB. Safe from any goroutine;
// the change is applied with a 50 ms ramp.
func (b *Bus) SetMasterDB(db float64) {
	b.masterDB.Store(math.Float64bits(db))
}

// SetLimiter turns the master limiter on or off (on by default). Safe from
// any goroutine.
func (b *Bus) SetLimiter(on bool) { b.limiterOn.Store(on) }

// Limiter reports whether the limiter is on.
func (b *Bus) Limiter() bool { return b.limiterOn.Load() }

// TakeLimiterReduction returns the maximum limiter reduction (dB, ≥ 0)
// since the last call and resets it. Meant for the UI.
func (b *Bus) TakeLimiterReduction() float64 {
	return float64(math.Float32frombits(b.limitGR.Swap(0)))
}

// MasterDB returns the master volume set.
func (b *Bus) MasterDB() float64 {
	return math.Float64frombits(b.masterDB.Load())
}

// Process fills buf (interleaved, Channels channels). Called by the audio thread.
func (b *Bus) Process(buf []float32) {
	if box := b.renderer.Load(); box != nil {
		box.r.Render(buf)
	} else {
		clear(buf)
	}

	if db := b.MasterDB(); db != b.lastDB {
		b.lastDB = db
		b.ramp.Set(dsp.DBToLinear(db), int(masterRampSeconds*float64(b.sampleRate)))
	}

	if !b.ramp.Done() || b.ramp.Value() != 1 {
		for i := 0; i+Channels <= len(buf); i += Channels {
			g := float32(b.ramp.Next())
			for c := range Channels {
				buf[i+c] *= g
			}
		}
	}

	b.limiter.SetEnabled(b.limiterOn.Load())
	b.limiter.Process(buf)
	if gr := b.limiter.TakeMaxReduction(); gr > 0 {
		publishMax(&b.limitGR, float32(gr))
	}

	var p float32
	for i, v := range buf {
		switch {
		case v > 1:
			buf[i] = 1
		case v < -1:
			buf[i] = -1
		}
		if v < 0 {
			v = -v
		}
		if v > p {
			p = v
		}
	}
	publishMax(&b.peak, p)
	if t := b.tap.Load(); t != nil {
		t.write(buf, b.sampleRate)
	}
}

// TakePeak returns the absolute (linear) peak since the last call and
// resets it. Meant for the UI, which reads it at ~30 Hz.
func (b *Bus) TakePeak() float64 {
	return float64(math.Float32frombits(b.peak.Swap(0)))
}
