// Package engine contiene il motore audio: dispositivi, uscite, mixer e voci.
// Non conosce lo show né l'interfaccia: riceve solo parametri numerici.
package engine

import (
	"math"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// Channels è il numero di canali di uscita del motore (stereo).
const Channels = 2

// masterRampSeconds è la durata della rampa applicata ai cambi di volume master.
const masterRampSeconds = 0.05

// Renderer produce audio per un'uscita. Render viene chiamato dal thread audio:
// deve riempire tutto buf (campioni interleaved, Channels canali) senza
// allocare, senza bloccare e senza fare I/O.
type Renderer interface {
	Render(buf []float32)
}

// Bus è la parte finale di un'uscita: chiama il renderer, applica il volume
// master con una rampa, il limiter (se attivo) e il clip finale a ±1 (vedi
// specs/03-motore-audio.md#mixer). Non dipende dal dispositivo, quindi si usa
// anche per il render offline nei test.
type Bus struct {
	sampleRate int
	renderer   atomic.Pointer[rendererBox]

	masterDB atomic.Uint64 // float64 bits, scritto da qualsiasi goroutine
	ramp     dsp.Ramp      // solo thread audio
	lastDB   float64       // solo thread audio

	peak atomic.Uint32 // float32 bits: picco dall'ultima lettura (vedi TakePeak)

	limiter   *dsp.Limiter // solo thread audio
	limiterOn atomic.Bool
	limitGR   atomic.Uint32 // float32 bits: riduzione massima del limiter (dB) dall'ultima lettura

	tap atomic.Pointer[Tap] // presa sul mix finale (nil = nessuna)
}

// SetTap collega (o, con nil, scollega) la presa del bus. Sicuro da
// qualsiasi goroutine.
func (b *Bus) SetTap(t *Tap) { b.tap.Store(t) }

type rendererBox struct{ r Renderer }

// NewBus crea un bus alla frequenza indicata, con volume master a 0 dB.
func NewBus(sampleRate int) *Bus {
	b := &Bus{sampleRate: sampleRate, ramp: dsp.NewRamp(1), limiter: dsp.NewLimiter(sampleRate)}
	b.masterDB.Store(math.Float64bits(0))
	b.limiterOn.Store(true)
	return b
}

// SampleRate restituisce la frequenza di campionamento del bus.
func (b *Bus) SampleRate() int { return b.sampleRate }

// SetRenderer imposta la sorgente audio del bus (nil = silenzio).
func (b *Bus) SetRenderer(r Renderer) {
	if r == nil {
		b.renderer.Store(nil)
		return
	}
	b.renderer.Store(&rendererBox{r: r})
}

// SetMasterDB imposta il volume master in dB. Sicuro da qualsiasi goroutine;
// il cambio viene applicato con una rampa di 50 ms.
func (b *Bus) SetMasterDB(db float64) {
	b.masterDB.Store(math.Float64bits(db))
}

// SetLimiter accende o spegne il limiter master (acceso di default). Sicuro da
// qualsiasi goroutine.
func (b *Bus) SetLimiter(on bool) { b.limiterOn.Store(on) }

// Limiter indica se il limiter è acceso.
func (b *Bus) Limiter() bool { return b.limiterOn.Load() }

// TakeLimiterReduction restituisce la riduzione massima del limiter (dB, ≥ 0)
// dall'ultima chiamata e la azzera. Pensato per la UI.
func (b *Bus) TakeLimiterReduction() float64 {
	return float64(math.Float32frombits(b.limitGR.Swap(0)))
}

// MasterDB restituisce il volume master impostato.
func (b *Bus) MasterDB() float64 {
	return math.Float64frombits(b.masterDB.Load())
}

// Process riempie buf (interleaved, Channels canali). Chiamato dal thread audio.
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

// TakePeak restituisce il picco assoluto (lineare) dall'ultima chiamata e lo
// azzera. Pensato per la UI, che lo legge a ~30 Hz.
func (b *Bus) TakePeak() float64 {
	return float64(math.Float32frombits(b.peak.Swap(0)))
}
