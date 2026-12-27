package engine

import (
	"math/bits"
	"sync/atomic"
)

// Tap is a bus tap (see specs/03-audio-engine.md#bus-taps): the
// bus audio thread copies the final mix into it, a single reader drains it from its
// own thread. It is a lock-free ring buffer with a single writer and a single
// reader; if the reader is slow new blocks are discarded (and the
// reader learns it from Overflowed): the writer never waits.
type Tap struct {
	buf  []float32
	mask uint64

	w atomic.Uint64 // samples written (only the writer increments it)
	r atomic.Uint64 // samples read (only the reader increments it)

	rate     atomic.Int64 // writer sample rate (0 = it has not written yet)
	block    atomic.Int64 // frames of the last block written
	overflow atomic.Bool
	active   atomic.Bool // there is a reader: without one, the writer copies nothing
}

// NewTap creates a tap able to hold at least frames frames.
func NewTap(frames int) *Tap {
	n := uint64(max(frames, 1024) * Channels)
	size := uint64(1) << bits.Len64(n-1) // power of 2
	return &Tap{buf: make([]float32, size), mask: size - 1}
}

// SetActive turns copying on or off. It must be called by the reader; when turning off,
// the content is discarded.
func (t *Tap) SetActive(on bool) {
	if !on {
		t.r.Store(t.w.Load())
	}
	t.active.Store(on)
}

// write copies a block (called by the bus audio thread).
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

// Rate returns the writer sample rate (0 if it has not written yet).
func (t *Tap) Rate() int { return int(t.rate.Load()) }

// BlockFrames returns the size of the last block written.
func (t *Tap) BlockFrames() int { return int(t.block.Load()) }

// Available returns the frames ready to be read.
func (t *Tap) Available() int { return int((t.w.Load() - t.r.Load()) / Channels) }

// CapacityFrames returns the capacity in frames.
func (t *Tap) CapacityFrames() int { return len(t.buf) / Channels }

// Overflowed reports (and resets) whether the writer had to discard blocks.
func (t *Tap) Overflowed() bool { return t.overflow.Swap(false) }

// readFrame reads a frame (false if there are none).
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

// Skip discards the oldest frames, leaving keep to read.
func (t *Tap) Skip(keep int) {
	w, r := t.w.Load(), t.r.Load()
	if avail := (w - r) / Channels; avail > uint64(max(keep, 0)) {
		t.r.Store(w - uint64(max(keep, 0))*Channels)
	}
}
