package engine

import (
	"sync/atomic"
	"time"
)

// Stats describes the behavior of the audio driver callback.
type Stats struct {
	Callbacks    uint64        // total calls
	FramesLast   uint32        // frames requested in the last call
	MaxProcess   time.Duration // maximum time spent in the mixer for one call
	MaxInterval  time.Duration // maximum interval between two calls
	Late         uint64        // calls that arrived later than 1.5× the expected period
	Overruns     uint64        // calls in which the mixer took longer than the period
	PeriodFrames uint32        // most frequent frames per call (last observed)
}

// callbackStats is updated by the audio thread without locks or allocations.
type callbackStats struct {
	callbacks  atomic.Uint64
	framesLast atomic.Uint32
	maxProc    atomic.Int64
	maxGap     atomic.Int64
	late       atomic.Uint64
	overruns   atomic.Uint64
	lastStart  int64 // audio thread only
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
