package core

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/loudness"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Analisi loudness e livellamento (vedi specs/06-dinamica-livellamento.md).

const (
	// MaxLevelGainDB è il guadagno massimo applicato dal livellamento.
	MaxLevelGainDB = 12.0
	// LevelCeilingDBTP è il true peak massimo dopo il livellamento.
	LevelCeilingDBTP = -1.0
	// MinTargetLUFS e MaxTargetLUFS limitano il target di livellamento.
	MinTargetLUFS = -30.0
	MaxTargetLUFS = -8.0
	// DefaultTargetLUFS è il target dei nuovi show se non indicato.
	DefaultTargetLUFS = -16.0
)

// masterLimiterActive dice se il limiter master protegge dai picchi: in quel
// caso il livellamento non limita il guadagno sul true peak. Il limiter
// arriva con M6: fino ad allora il guadagno si limita sempre.
func masterLimiterActive(*show.Show) bool { return false }

// AnalysisProgress è l'avanzamento delle analisi loudness in corso.
type AnalysisProgress struct {
	Done, Total int
}

type loudJob struct {
	cueID, path string
	start, end  float64
	size        int64
	mtime, key  string
}

// analyzer misura il loudness in background (un worker per CPU, max 4).
type analyzer struct {
	c       *Core
	jobs    chan loudJob
	pending map[string]string // cueID → chiave del job in coda (con c.mu)
	done    int
	total   int
	auto    bool       // analisi automatica delle cue aggiunte o modificate
	levels  [][]string // richieste di livellamento in attesa delle misure
}

func newAnalyzer(c *Core, quit <-chan struct{}) *analyzer {
	a := &analyzer{c: c, jobs: make(chan loudJob, 4096), pending: map[string]string{}, auto: true}
	for range min(runtime.NumCPU(), 4) {
		go a.worker(quit)
	}
	return a
}

func measured(q *show.Cue) bool { return q.LoudnessMeasured() }

// requestLocked mette in coda la misura della cue (se force, anche se ne ha
// già una valida). Restituisce true se la misura è in coda.
func (a *analyzer) requestLocked(q *show.Cue, force bool) bool {
	if q.AudioFile == nil || *q.AudioFile == "" || (!force && measured(q)) {
		return false
	}
	size, mtime, ok := fileStamp(*q.AudioFile)
	if !ok {
		return false
	}
	j := loudJob{cueID: q.ID, path: *q.AudioFile, start: q.Start, end: q.EndSeconds(), size: size, mtime: mtime}
	j.key = fmt.Sprintf("%s|%s|%d|%g|%g", j.path, j.mtime, j.size, j.start, j.end)
	if a.pending[q.ID] == j.key {
		return true
	}
	select {
	case a.jobs <- j:
		a.pending[q.ID] = j.key
		a.total++
		return true
	default:
		return false // coda piena
	}
}

// autoLocked mette in coda la misura se l'analisi automatica è attiva.
func (a *analyzer) autoLocked(q *show.Cue) {
	if a.auto {
		a.requestLocked(q, false)
	}
}

func (a *analyzer) resetLocked() {
	clear(a.pending) // i job in coda vengono scartati
	a.done, a.total = 0, 0
	a.levels = nil
}

func (a *analyzer) worker(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case j := <-a.jobs:
			a.c.mu.Lock()
			current := a.pending[j.cueID] == j.key
			a.c.mu.Unlock()
			var r loudness.Result
			var err error
			if current {
				r, err = loudness.MeasureFile(j.path, j.start, j.end, quit)
				if errors.Is(err, loudness.ErrStopped) {
					return
				}
				if err != nil {
					slog.Warn("analisi loudness", "file", j.path, "err", err)
				}
			}
			a.finish(j, r, current && err == nil)
		}
	}
}

func (a *analyzer) finish(j loudJob, r loudness.Result, ok bool) {
	c := a.c
	c.mu.Lock()
	a.done++
	if a.pending[j.cueID] == j.key {
		delete(a.pending, j.cueID)
		if q, _, _ := c.show.FindCue(j.cueID); ok && q != nil && q.AudioFile != nil && *q.AudioFile == j.path &&
			q.Start == j.start && q.EndSeconds() == j.end {
			an := q.Analysis
			if an == nil || an.FileSize != j.size || an.FileMtime != j.mtime {
				an = &show.Analysis{FileSize: j.size, FileMtime: j.mtime}
			}
			an.IntegratedLUFS = nil
			if r.HasLoudness {
				an.IntegratedLUFS = ptrTo(math.Round(r.IntegratedLUFS*100) / 100)
			}
			an.TruePeakDBTP = ptrTo(math.Round(max(r.TruePeakDBTP, show.MinVolumeDB)*100) / 100)
			an.MeasuredRange = &[2]float64{j.start, j.end}
			q.Analysis = an
			c.version++ // è una cache: non rende lo show "modificato"
		}
	}
	if len(a.pending) == 0 {
		a.done, a.total = 0, 0
	}
	a.checkLevelsLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvAnalysis})
}

// progressLocked restituisce l'avanzamento delle analisi.
func (a *analyzer) progressLocked() AnalysisProgress {
	return AnalysisProgress{Done: a.done, Total: a.total}
}

func (a *analyzer) analyzingCopy() map[string]bool {
	out := make(map[string]bool, len(a.pending))
	for id := range a.pending {
		out[id] = true
	}
	return out
}

func ptrTo[T any](v T) *T { return &v }

// ---------------------------------------------------------------- comandi

// analyzeLocked mette in coda la misura delle cue indicate.
func (c *Core) analyzeLocked(ids []string, force bool) error {
	for _, id := range ids {
		q, _, _ := c.show.FindCue(id)
		if q == nil {
			return ErrNotFound
		}
		c.play.loud.requestLocked(q, force)
	}
	c.emit(Event{Kind: EvAnalysis})
	return nil
}

// levelLocked livella le cue: quelle senza misura valida vengono prima
// analizzate, e il livellamento si applica (in un solo passo di annulla)
// quando tutte le misure sono pronte.
func (c *Core) levelLocked(ids []string) error {
	var waiting []string
	for _, id := range ids {
		q, _, _ := c.show.FindCue(id)
		if q == nil {
			return ErrNotFound
		}
		if c.play.loud.requestLocked(q, false) {
			waiting = append(waiting, id)
		}
	}
	if len(waiting) == 0 {
		return c.applyLevelLocked(ids)
	}
	c.play.loud.levels = append(c.play.loud.levels, slices.Clone(ids))
	c.emit(Event{Kind: EvAnalysis})
	c.emit(Event{Kind: EvInfo, Message: fmt.Sprintf("analisi di %d cue prima del livellamento…", len(waiting))})
	return nil
}

// checkLevelsLocked applica le richieste di livellamento le cui misure sono
// tutte pronte (o fallite).
func (a *analyzer) checkLevelsLocked() {
	keep := a.levels[:0]
	var ready [][]string
	for _, ids := range a.levels {
		if slices.ContainsFunc(ids, func(id string) bool { _, ok := a.pending[id]; return ok }) {
			keep = append(keep, ids)
		} else {
			ready = append(ready, ids)
		}
	}
	a.levels = keep
	for _, ids := range ready {
		if a.c.locked {
			a.c.emit(Event{Kind: EvWarning, Message: "livellamento annullato: " + ErrLocked.Error()})
			continue
		}
		if err := a.c.applyLevelLocked(ids); err != nil {
			a.c.emit(Event{Kind: EvWarning, Message: err.Error()})
		}
	}
}

// LevelGain calcola il guadagno di livellamento di una cue misurata: target −
// loudness, al massimo +12 dB e, se peakLimit, senza portare il true peak
// oltre −1 dBTP. limited dice se il guadagno è stato ridotto.
func LevelGain(target, integrated, truePeak float64, peakLimit bool) (gain float64, limited bool) {
	gain = target - integrated
	if gain > MaxLevelGainDB {
		gain, limited = MaxLevelGainDB, true
	}
	if peakLimit && truePeak+gain > LevelCeilingDBTP {
		gain, limited = LevelCeilingDBTP-truePeak, true
	}
	return math.Round(gain*10) / 10, limited
}

func (c *Core) applyLevelLocked(ids []string) error {
	target := c.show.Settings.LoudnessTargetLUFS
	var g opGroup
	var leveled, limited int
	var skipped []string
	for _, id := range ids {
		q, _, _ := c.show.FindCue(id)
		if q == nil {
			continue
		}
		if !measured(q) || q.Analysis.IntegratedLUFS == nil {
			skipped = append(skipped, q.Name)
			continue
		}
		peakLimit := !masterLimiterActive(c.show) && (q.Compressor == nil || !q.Compressor.Enabled) &&
			q.Analysis.TruePeakDBTP != nil
		tp := 0.0
		if peakLimit {
			tp = *q.Analysis.TruePeakDBTP
		}
		gain, lim := LevelGain(target, *q.Analysis.IntegratedLUFS, tp, peakLimit)
		if lim {
			limited++
		}
		leveled++
		g = append(g, opSetCue{id: id, f: CueFields{LevelGainDB: &gain}})
	}
	if len(g) > 0 {
		if err := c.doLocked(g, ""); err != nil {
			return err
		}
	}
	msg := fmt.Sprintf("livellate %d cue a %s LUFS", leveled, strings.Replace(fmt.Sprintf("%g", target), "-", "−", 1))
	if limited > 0 {
		msg += fmt.Sprintf(" (%d limitate dal picco o dal massimo di +%g dB)", limited, MaxLevelGainDB)
	}
	if len(skipped) > 0 {
		msg += fmt.Sprintf("; senza misura (silenzio, troppo corte o file illeggibili): %s", strings.Join(skipped, ", "))
		c.emit(Event{Kind: EvWarning, Message: msg})
	} else {
		c.emit(Event{Kind: EvInfo, Message: msg})
	}
	return nil
}

// SetAutoAnalyze attiva o disattiva l'analisi automatica delle cue aggiunte
// (impostazione dell'app).
func (c *Core) SetAutoAnalyze(on bool) {
	c.mu.Lock()
	c.play.loud.auto = on
	c.mu.Unlock()
}
