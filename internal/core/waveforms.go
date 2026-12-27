package core

import (
	"errors"
	"log/slog"

	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/waveform"
)

// waveforms computes in the background the waveform of cues that do not have it
// cached (one file at a time: it is an analysis, it must not steal CPU from
// clip preparation).
type waveforms struct {
	c       *Core
	jobs    chan waveJob
	pending map[string]string // cueID → key of the queued job (with c.mu)
}

type waveJob struct {
	cueID, path, mtime string
	size               int64
	key                string
}

func newWaveforms(c *Core, quit <-chan struct{}) *waveforms {
	w := &waveforms{c: c, jobs: make(chan waveJob, 4096), pending: map[string]string{}}
	go w.run(quit)
	return w
}

// requestLocked queues the computation if the cue does not have the waveform of the
// current file.
func (w *waveforms) requestLocked(q *show.Cue) {
	a := q.Analysis
	path, _ := w.c.play.audioFileLocked(q)
	if a == nil || a.Waveform != "" || path == "" {
		return
	}
	j := waveJob{cueID: q.ID, path: path, size: a.FileSize, mtime: a.FileMtime}
	j.key = j.path + "|" + j.mtime
	if w.pending[q.ID] == j.key {
		return
	}
	select {
	case w.jobs <- j:
		w.pending[q.ID] = j.key
	default: // queue full: try again at the next preparation
	}
}

func (w *waveforms) run(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case j := <-w.jobs:
			peaks, err := waveform.Compute(j.path, quit)
			w.c.mu.Lock()
			if w.pending[j.cueID] == j.key {
				delete(w.pending, j.cueID)
			}
			stored := false
			if errors.Is(err, waveform.ErrStopped) {
				w.c.mu.Unlock()
				return
			}
			if err != nil {
				slog.Warn("forma d'onda", "file", j.path, "err", err)
			} else if q, _, _ := w.c.show.FindCue(j.cueID); q != nil && w.c.play.trackFileIs(q, j.path) &&
				q.Analysis != nil && q.Analysis.FileSize == j.size && q.Analysis.FileMtime == j.mtime {
				// It is a cache: it does not mark the show as "modified".
				q.Analysis.Waveform = peaks.Encode()
				w.c.version++
				stored = true
			}
			w.c.mu.Unlock()
			if stored {
				w.c.emit(Event{Kind: EvCueStatus})
			}
		}
	}
}
