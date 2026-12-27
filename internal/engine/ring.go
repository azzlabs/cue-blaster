package engine

import "sync/atomic"

// ring is a lock-free single-producer / single-consumer circular buffer of
// float32 samples: only the file reader goroutine writes, only the
// audio thread reads.
type ring struct {
	buf  []float32
	mask uint64
	w    atomic.Uint64 // total samples written
	r    atomic.Uint64 // total samples read
}

func newRing(samples int) *ring {
	size := 1
	for size < samples {
		size <<= 1
	}
	return &ring{buf: make([]float32, size), mask: uint64(size - 1)}
}

// available returns the readable samples.
func (q *ring) available() int { return int(q.w.Load() - q.r.Load()) }

// space returns the writable samples.
func (q *ring) space() int { return len(q.buf) - q.available() }

// write copies p (or as much as fits) and returns the samples written. Producer only.
func (q *ring) write(p []float32) int {
	w := q.w.Load()
	n := min(len(p), len(q.buf)-int(w-q.r.Load()))
	for i := range n {
		q.buf[(w+uint64(i))&q.mask] = p[i]
	}
	q.w.Store(w + uint64(n))
	return n
}

// read copies up to len(p) samples into p and returns how many. Consumer only.
func (q *ring) read(p []float32) int {
	r := q.r.Load()
	n := min(len(p), int(q.w.Load()-r))
	for i := range n {
		p[i] = q.buf[(r+uint64(i))&q.mask]
	}
	q.r.Store(r + uint64(n))
	return n
}
