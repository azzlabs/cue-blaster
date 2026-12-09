package engine

import "sync/atomic"

// ring è un buffer circolare single-producer / single-consumer di campioni
// float32, senza lock: scrive solo la goroutine di lettura del file, legge
// solo il thread audio.
type ring struct {
	buf  []float32
	mask uint64
	w    atomic.Uint64 // campioni scritti in totale
	r    atomic.Uint64 // campioni letti in totale
}

func newRing(samples int) *ring {
	size := 1
	for size < samples {
		size <<= 1
	}
	return &ring{buf: make([]float32, size), mask: uint64(size - 1)}
}

// available restituisce i campioni leggibili.
func (q *ring) available() int { return int(q.w.Load() - q.r.Load()) }

// space restituisce i campioni scrivibili.
func (q *ring) space() int { return len(q.buf) - q.available() }

// write copia p (o quanto ci sta) e restituisce i campioni scritti. Solo produttore.
func (q *ring) write(p []float32) int {
	w := q.w.Load()
	n := min(len(p), len(q.buf)-int(w-q.r.Load()))
	for i := range n {
		q.buf[(w+uint64(i))&q.mask] = p[i]
	}
	q.w.Store(w + uint64(n))
	return n
}

// read copia in p fino a len(p) campioni e restituisce quanti. Solo consumatore.
func (q *ring) read(p []float32) int {
	r := q.r.Load()
	n := min(len(p), int(q.w.Load()-r))
	for i := range n {
		p[i] = q.buf[(r+uint64(i))&q.mask]
	}
	q.r.Store(r + uint64(n))
	return n
}
