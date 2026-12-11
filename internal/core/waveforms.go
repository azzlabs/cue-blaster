package core

import (
	"errors"
	"log/slog"

	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/waveform"
)

// waveforms calcola in background la forma d'onda delle cue che non l'hanno
// in cache (un file alla volta: è un'analisi, non deve rubare CPU alla
// preparazione delle clip).
type waveforms struct {
	c       *Core
	jobs    chan waveJob
	pending map[string]string // cueID → chiave del job in coda (con c.mu)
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

// requestLocked mette in coda il calcolo se la cue non ha la forma d'onda del
// file attuale.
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
	default: // coda piena: si riprova alla prossima preparazione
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
				// È una cache: non rende lo show "modificato".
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
