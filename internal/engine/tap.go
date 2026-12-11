package engine

import (
	"math/bits"
	"sync/atomic"
)

// Tap è la presa di un bus (vedi specs/03-motore-audio.md#prese-sul-bus): il
// thread audio del bus ci copia il mix finale, un solo lettore lo svuota dal
// proprio thread. È un ring buffer senza lock con un solo scrittore e un solo
// lettore; se il lettore è lento i blocchi nuovi vengono scartati (e il
// lettore lo sa da Overflowed): lo scrittore non aspetta mai.
type Tap struct {
	buf  []float32
	mask uint64

	w atomic.Uint64 // campioni scritti (solo lo scrittore lo incrementa)
	r atomic.Uint64 // campioni letti (solo il lettore lo incrementa)

	rate     atomic.Int64 // frequenza dello scrittore (0 = non ha ancora scritto)
	block    atomic.Int64 // frame dell'ultimo blocco scritto
	overflow atomic.Bool
	active   atomic.Bool // c'è un lettore: senza, lo scrittore non copia nulla
}

// NewTap crea una presa capace di almeno frames frame.
func NewTap(frames int) *Tap {
	n := uint64(max(frames, 1024) * Channels)
	size := uint64(1) << bits.Len64(n-1) // potenza di 2
	return &Tap{buf: make([]float32, size), mask: size - 1}
}

// SetActive accende o spegne la copia. Va chiamato dal lettore; spegnendo,
// il contenuto viene scartato.
func (t *Tap) SetActive(on bool) {
	if !on {
		t.r.Store(t.w.Load())
	}
	t.active.Store(on)
}

// write copia un blocco (chiamato dal thread audio del bus).
func (t *Tap) write(buf []float32, rate int) {
	if !t.active.Load() || len(buf) == 0 {
		return
	}
	t.rate.Store(int64(rate))
	t.block.Store(int64(len(buf) / Channels))
	w, r := t.w.Load(), t.r.Load()
	if uint64(len(t.buf))-(w-r) < uint64(len(buf)) {
		t.overflow.Store(true)
		return
	}
	i := w & t.mask
	n := copy(t.buf[i:], buf)
	copy(t.buf, buf[n:])
	t.w.Store(w + uint64(len(buf)))
}

// Rate restituisce la frequenza dello scrittore (0 se non ha ancora scritto).
func (t *Tap) Rate() int { return int(t.rate.Load()) }

// BlockFrames restituisce la dimensione dell'ultimo blocco scritto.
func (t *Tap) BlockFrames() int { return int(t.block.Load()) }

// Available restituisce i frame pronti da leggere.
func (t *Tap) Available() int { return int((t.w.Load() - t.r.Load()) / Channels) }

// CapacityFrames restituisce la capacità in frame.
func (t *Tap) CapacityFrames() int { return len(t.buf) / Channels }

// Overflowed dice (e azzera) se lo scrittore ha dovuto scartare blocchi.
func (t *Tap) Overflowed() bool { return t.overflow.Swap(false) }

// readFrame legge un frame (false se non ce ne sono).
func (t *Tap) readFrame(f *[Channels]float32) bool {
	r := t.r.Load()
	if t.w.Load()-r < Channels {
		return false
	}
	for c := range Channels {
		f[c] = t.buf[(r+uint64(c))&t.mask]
	}
	t.r.Store(r + Channels)
	return true
}

// Skip scarta i frame più vecchi lasciandone keep da leggere.
func (t *Tap) Skip(keep int) {
	w, r := t.w.Load(), t.r.Load()
	if avail := (w - r) / Channels; avail > uint64(max(keep, 0)) {
		t.r.Store(w - uint64(max(keep, 0))*Channels)
	}
}
