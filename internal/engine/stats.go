package engine

import (
	"sync/atomic"
	"time"
)

// Stats descrive il comportamento del callback del driver audio.
type Stats struct {
	Callbacks    uint64        // chiamate totali
	FramesLast   uint32        // frame richiesti nell'ultima chiamata
	MaxProcess   time.Duration // tempo massimo speso nel mixer per una chiamata
	MaxInterval  time.Duration // intervallo massimo tra due chiamate
	Late         uint64        // chiamate arrivate oltre 1,5× il periodo atteso
	Overruns     uint64        // chiamate in cui il mixer ha impiegato più del periodo
	PeriodFrames uint32        // frame per chiamata più frequenti (ultima osservata)
}

// callbackStats è aggiornato dal thread audio senza lock né allocazioni.
type callbackStats struct {
	callbacks  atomic.Uint64
	framesLast atomic.Uint32
	maxProc    atomic.Int64
	maxGap     atomic.Int64
	late       atomic.Uint64
	overruns   atomic.Uint64
	lastStart  int64 // solo thread audio
}

func storeMax(a *atomic.Int64, v int64) {
	for {
		old := a.Load()
		if v <= old || a.CompareAndSwap(old, v) {
			return
		}
	}
}

func (s *callbackStats) record(start time.Time, proc time.Duration, frames uint32, rate int) {
	now := start.UnixNano()
	period := time.Duration(int64(frames) * int64(time.Second) / int64(rate))
	if s.lastStart != 0 {
		gap := now - s.lastStart
		storeMax(&s.maxGap, gap)
		if time.Duration(gap) > period*3/2 {
			s.late.Add(1)
		}
	}
	s.lastStart = now
	storeMax(&s.maxProc, int64(proc))
	if proc > period {
		s.overruns.Add(1)
	}
	s.framesLast.Store(frames)
	s.callbacks.Add(1)
}

func (s *callbackStats) snapshot() Stats {
	return Stats{
		Callbacks:    s.callbacks.Load(),
		FramesLast:   s.framesLast.Load(),
		MaxProcess:   time.Duration(s.maxProc.Load()),
		MaxInterval:  time.Duration(s.maxGap.Load()),
		Late:         s.late.Load(),
		Overruns:     s.overruns.Load(),
		PeriodFrames: s.framesLast.Load(),
	}
}
