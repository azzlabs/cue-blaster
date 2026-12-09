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

// Bus è la parte finale di un'uscita: chiama il renderer e applica il volume
// master con una rampa. Non dipende dal dispositivo, quindi si usa anche per il
// render offline nei test.
type Bus struct {
	sampleRate int
	renderer   atomic.Pointer[rendererBox]

	masterDB atomic.Uint64 // float64 bits, scritto da qualsiasi goroutine
	ramp     dsp.Ramp      // solo thread audio
	lastDB   float64       // solo thread audio

	peak atomic.Uint32 // float32 bits: picco dall'ultima lettura (vedi TakePeak)
}

type rendererBox struct{ r Renderer }

// NewBus crea un bus alla frequenza indicata, con volume master a 0 dB.
func NewBus(sampleRate int) *Bus {
	b := &Bus{sampleRate: sampleRate, ramp: dsp.NewRamp(1)}
	b.masterDB.Store(math.Float64bits(0))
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

	var p float32
	for _, v := range buf {
		if v < 0 {
			v = -v
		}
		if v > p {
			p = v
		}
	}
	for {
		old := b.peak.Load()
		if p <= math.Float32frombits(old) || b.peak.CompareAndSwap(old, math.Float32bits(p)) {
			break
		}
	}
}

// TakePeak restituisce il picco assoluto (lineare) dall'ultima chiamata e lo
// azzera. Pensato per la UI, che lo legge a ~30 Hz.
func (b *Bus) TakePeak() float64 {
	return float64(math.Float32frombits(b.peak.Swap(0)))
}
