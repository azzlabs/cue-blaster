package core

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/loudness"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Loudness analysis and leveling (see specs/06-dynamics-and-leveling.md).

const (
	// MaxLevelGainDB is the maximum gain applied by leveling.
	MaxLevelGainDB = 12.0
	// LevelCeilingDBTP is the maximum true peak after leveling.
	LevelCeilingDBTP = -1.0
	// MinTargetLUFS and MaxTargetLUFS bound the leveling target.
	MinTargetLUFS = -30.0
	MaxTargetLUFS = -8.0
	// DefaultTargetLUFS is the target of new shows if not given.
	DefaultTargetLUFS = -16.0
)

// masterLimiterActive reports whether the master limiter protects against peaks: in that
// case leveling does not limit the gain on the true peak.
func masterLimiterActive(s *show.Show) bool { return s.Settings.Outputs.Main.Limiter }

// AnalysisProgress is the progress of the loudness analyses in progress.
type AnalysisProgress struct {
	Done, Total int
}

type loudJob struct {
	cueID, path string
	start, end  float64
	size        int64
	mtime, key  string

	// Gain search through the processing (proc): EQ and/or
	// compressor.
	proc        bool
	comp        *dsp.CompParams
	eq          *dsp.EQGains
	target, raw float64
	req         *levelReq
	gen         int
}

// levelReq is a leveling request: it waits for the file measurements, then
// searches the gain of the cues with a compressor, and applies everything together.
type levelReq struct {
	ids      []string
	launched bool                  // compressor searches started
	waiting  int                   // searches in progress
	comp     map[string]compResult // cueID → gain found
}

type compResult struct {
	gain    float64
	lufs    float64 // loudness measured through the processing, with gain
	limited bool
	ok      bool
	key     string // state of the cue when the search started
}

// analyzer measures loudness in the background (one worker per CPU, max 4).
type analyzer struct {
	c        *Core
	jobs     chan loudJob
	pending  map[string]string // cueID → key of the queued measurement job (with c.mu)
	compBusy map[string]int    // cueID → compressor searches in progress
	gen      int               // changes at every reset: old results are discarded
	done     int
	total    int
	auto     bool        // automatic analysis of added or edited cues
	levels   []*levelReq // leveling requests in progress
}

func newAnalyzer(c *Core, quit <-chan struct{}) *analyzer {
	a := &analyzer{c: c, jobs: make(chan loudJob, 4096), pending: map[string]string{}, compBusy: map[string]int{}, auto: true}
	for range min(runtime.NumCPU(), 4) {
		go a.worker(quit)
	}
	return a
}

func measured(q *show.Cue) bool { return q.LoudnessMeasured() }

// requestLocked queues the cue's measurement (if force, even if it already has
// a valid one). It returns true if the measurement is queued.
func (a *analyzer) requestLocked(q *show.Cue, force bool) bool {
	path, stamp := a.c.play.audioFileLocked(q)
	if path == "" || (!force && measured(q)) {
		return false
	}
	size, mtime, ok := fileStamp(stamp)
	if !ok || a.c.play.damagedLocked(path) != nil { // a damaged file is not re-measured
		return false
	}
	j := loudJob{cueID: q.ID, path: path, start: q.Start, end: q.EndSeconds(), size: size, mtime: mtime}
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
		return false // queue full
	}
}

// autoLocked queues the measurement if automatic analysis is on.
func (a *analyzer) autoLocked(q *show.Cue) {
	if a.auto {
		a.requestLocked(q, false)
	}
}

func (a *analyzer) resetLocked() {
	clear(a.pending) // queued jobs are discarded
	clear(a.compBusy)
	a.gen++
	a.done, a.total = 0, 0
	a.levels = nil
}

func (a *analyzer) idleLocked() bool { return len(a.pending) == 0 && len(a.compBusy) == 0 }

// compKey describes what the gain found through the
// compressor depends on: if it changes during the search, the result is no longer valid.
func (a *analyzer) compKey(q *show.Cue) string {
	file, _ := a.c.play.audioFileLocked(q)
	return fmt.Sprintf("%s|%s", file, q.ProcessingKey())
}

// requestCompLocked queues the search for the leveling gain
// through the cue's compressor.
func (a *analyzer) requestCompLocked(q *show.Cue, req *levelReq, target float64) {
	path, _ := a.c.play.audioFileLocked(q)
	j := loudJob{cueID: q.ID, path: path, start: q.Start, end: q.EndSeconds(),
		proc: true, comp: compParams(q), eq: eqGains(q), target: target, raw: *q.Analysis.IntegratedLUFS, req: req, gen: a.gen, key: a.compKey(q)}
	select {
	case a.jobs <- j:
		a.compBusy[q.ID]++
		a.total++
		req.waiting++
	default: // queue full: the cue stays without leveling
	}
}

func (a *analyzer) worker(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case j := <-a.jobs:
			if j.proc {
				var gain, lufs float64
				var lim bool
				err := withBudget(quit, compSearchPasses*measureBudget(j.size), func(stop <-chan struct{}) error {
					var err error
					gain, lufs, lim, err = levelThroughProcessing(j, stop)
					return err
				})
				if errors.Is(err, loudness.ErrStopped) {
					return
				}
				if err != nil {
					slog.Warn("leveling through the compressor", "file", j.path, "err", err)
					a.markDamaged(j, err)
				}
				a.finishComp(j, compResult{gain: gain, lufs: lufs, limited: lim, ok: err == nil, key: j.key})
				continue
			}
			a.c.mu.Lock()
			current := a.pending[j.cueID] == j.key
			a.c.mu.Unlock()
			var r loudness.Result
			var err error
			if current {
				// With a timeout: a damaged file the decoder struggles to read
				// must not stop the analysis of the other cues.
				err = withBudget(quit, measureBudget(j.size), func(stop <-chan struct{}) error {
					var err error
					r, err = loudness.MeasureFile(j.path, j.start, j.end, stop)
					return err
				})
				if errors.Is(err, loudness.ErrStopped) {
					return
				}
				if err != nil {
					slog.Warn("loudness analysis", "file", j.path, "err", err)
					a.markDamaged(j, err)
				}
			}
			a.finish(j, r, current && err == nil)
		}
	}
}

// measureBudget is the maximum time for a measurement: 20 s plus 1 s per MB. A healthy
// file decodes much faster (tens of times real time).
func measureBudget(size int64) time.Duration {
	return 20*time.Second + time.Duration(size>>20)*time.Second
}

// withBudget runs f with a stop channel that closes when the app
// quits (quit) or when budget expires. If the time expires it returns
// errSlowFile; if f does not return even after the stop (decoder stuck inside
// a read) it is abandoned.
func withBudget(quit <-chan struct{}, budget time.Duration, f func(stop <-chan struct{}) error) error {
	stop := make(chan struct{})
	var expired atomic.Bool
	done := make(chan struct{})
	defer close(done)
	go func() {
		timer := time.NewTimer(budget)
		defer timer.Stop()
		select {
		case <-quit:
		case <-timer.C:
			expired.Store(true)
		case <-done:
			return
		}
		close(stop)
	}()
	_, err, ok := withTimeout(budget+5*time.Second, func() (struct{}, error) { return struct{}{}, f(stop) }, nil)
	if !ok || (expired.Load() && errors.Is(err, loudness.ErrStopped)) {
		return errSlowFile
	}
	return err
}

// markDamaged marks the measured file if the error indicates damage, and
// reports it.
func (a *analyzer) markDamaged(j loudJob, err error) {
	c := a.c
	c.mu.Lock()
	warn := c.play.markCueDamagedLocked(j.cueID, err)
	c.mu.Unlock()
	if warn != "" {
		c.emit(Event{Kind: EvCueStatus})
		c.emit(Event{Kind: EvWarning, Message: warn})
	}
}

func (a *analyzer) finish(j loudJob, r loudness.Result, ok bool) {
	c := a.c
	c.mu.Lock()
	a.done++
	if a.pending[j.cueID] == j.key {
		delete(a.pending, j.cueID)
		if q, _, _ := c.show.FindCue(j.cueID); ok && q != nil && c.play.trackFileIs(q, j.path) &&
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
			c.version++ // it is a cache: it does not mark the show as "modified"
		}
	}
	if a.idleLocked() {
		a.done, a.total = 0, 0
	}
	a.checkLevelsLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvAnalysis})
}

func (a *analyzer) finishComp(j loudJob, r compResult) {
	c := a.c
	c.mu.Lock()
	if j.gen != a.gen { // show changed in the meantime
		c.mu.Unlock()
		return
	}
	a.done++
	if a.compBusy[j.cueID]--; a.compBusy[j.cueID] <= 0 {
		delete(a.compBusy, j.cueID)
	}
	j.req.comp[j.cueID] = r
	j.req.waiting--
	if a.idleLocked() {
		a.done, a.total = 0, 0
	}
	a.checkLevelsLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvAnalysis})
}

// Gain search through the compressor.
const (
	compSearchPasses    = 4
	compSearchTolerance = 0.05 // LU
)

// levelThroughProcessing searches the gain (before EQ and compressor) that
// brings the loudness of the processed signal to the target. The compressor makes the
// relationship non-linear (the slope is between 1/ratio and 1): it starts from the
// estimate on the raw file and corrects with the secant method.
// It also returns the loudness measured with the gain found.
func levelThroughProcessing(j loudJob, stop <-chan struct{}) (gain, lufs float64, limited bool, err error) {
	measure := func(g float64) (float64, error) {
		r, err := loudness.MeasureFileProcessed(j.path, j.start, j.end, stop, func(rate int) loudness.Processor {
			var comp *dsp.Compressor
			if j.comp != nil {
				comp = dsp.NewCompressor(*j.comp, rate)
			}
			var eq *dsp.EQ
			if j.eq != nil {
				eq = dsp.NewEQ(*j.eq, rate)
			}
			lin := float32(dsp.DBToLinear(g))
			return func(buf []float32) {
				for i := 0; i+1 < len(buf); i += 2 {
					l, r := buf[i]*lin, buf[i+1]*lin
					if eq != nil {
						l, r = eq.Process(l, r)
					}
					if comp != nil {
						l, r = comp.Process(l, r)
					}
					buf[i], buf[i+1] = l, r
				}
			}
		})
		if err == nil && !r.HasLoudness {
			err = i18n.NewError("err.no_loudness")
		}
		return r.IntegratedLUFS, err
	}
	clamp := func(g float64) float64 { return min(max(g, -60), MaxLevelGainDB) }

	g := clamp(j.target - j.raw)
	l, err := measure(g)
	if err != nil {
		return 0, 0, false, err
	}
	prevG, prevL, havePrev := 0.0, 0.0, false
	for pass := 1; pass < compSearchPasses && math.Abs(j.target-l) > compSearchTolerance; pass++ {
		slope := 1.0
		if havePrev && g != prevG {
			slope = min(max((l-prevL)/(g-prevG), 1/dsp.MaxRatio), 1)
		}
		next := clamp(g + (j.target-l)/slope)
		if next == g { // at the maximum (or minimum): it cannot go further
			break
		}
		prevG, prevL, havePrev = g, l, true
		g = next
		if l, err = measure(g); err != nil {
			return 0, 0, false, err
		}
	}
	limited = g >= MaxLevelGainDB && l < j.target-compSearchTolerance
	// The gain is rounded to a tenth: the measured loudness follows.
	rounded := math.Round(g*10) / 10
	return rounded, l + (rounded - g), limited, nil
}

// progressLocked returns the progress of the analyses.
func (a *analyzer) progressLocked() AnalysisProgress {
	return AnalysisProgress{Done: a.done, Total: a.total}
}

func (a *analyzer) analyzingCopy() map[string]bool {
	out := make(map[string]bool, len(a.pending)+len(a.compBusy))
	for id := range a.pending {
		out[id] = true
	}
	for id := range a.compBusy {
		out[id] = true
	}
	return out
}

func ptrTo[T any](v T) *T { return &v }

// ---------------------------------------------------------------- commands

// analyzeLocked queues the measurement of the given cues.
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

// levelLocked levels the cues: those without a valid measurement are first
// analyzed, those with a compressor on are leveled by measuring the
// compressed signal; the leveling is applied (in a single undo
// step) when everything is ready.
func (c *Core) levelLocked(ids []string) error {
	// Cues without audio (images) are not leveled.
	ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		q, _, _ := c.show.FindCue(id)
		if q == nil {
			return false
		}
		path, _ := c.play.audioFileLocked(q)
		return path == ""
	})
	var waiting int
	for _, id := range ids {
		q, _, _ := c.show.FindCue(id)
		if q == nil {
			return ErrNotFound
		}
		if c.play.loud.requestLocked(q, false) {
			waiting++
		}
	}
	req := &levelReq{ids: slices.Clone(ids), comp: map[string]compResult{}}
	a := c.play.loud
	a.levels = append(a.levels, req)
	a.checkLevelsLocked()
	if slices.Contains(a.levels, req) {
		c.emit(Event{Kind: EvAnalysis})
		c.emit(Event{Kind: EvInfo, Message: i18n.T("msg.analysis_before_level", max(waiting, req.waiting))})
	}
	return nil
}

// checkLevelsLocked advances the leveling requests: once the file measurements are
// ready it starts the compressor searches, once the searches are done it applies.
func (a *analyzer) checkLevelsLocked() {
	keep := a.levels[:0]
	var ready []*levelReq
	for _, req := range a.levels {
		if slices.ContainsFunc(req.ids, func(id string) bool { _, ok := a.pending[id]; return ok }) {
			keep = append(keep, req)
			continue
		}
		if !req.launched {
			req.launched = true
			target := a.c.show.Settings.LoudnessTargetLUFS
			for _, id := range req.ids {
				if q, _, _ := a.c.show.FindCue(id); q != nil && processingActive(q) && measured(q) && q.Analysis.IntegratedLUFS != nil {
					a.requestCompLocked(q, req, target)
				}
			}
		}
		if req.waiting > 0 {
			keep = append(keep, req)
		} else {
			ready = append(ready, req)
		}
	}
	a.levels = keep
	for _, req := range ready {
		if a.c.locked {
			a.c.emit(Event{Kind: EvWarning, Message: i18n.T("msg.level_cancelled", ErrLocked)})
			continue
		}
		if err := a.c.applyLevelLocked(req.ids, req.comp); err != nil {
			a.c.emit(Event{Kind: EvWarning, Message: err.Error()})
		}
	}
}

// LevelGain computes the leveling gain of a measured cue: target −
// loudness, at most +12 dB and, if peakLimit, without pushing the true peak
// beyond −1 dBTP. limited reports whether the gain was reduced.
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

func (c *Core) applyLevelLocked(ids []string, comp map[string]compResult) error {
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
		if processingActive(q) {
			r, ok := comp[id]
			if !ok || !r.ok || r.key != c.play.loud.compKey(q) { // search failed or cue changed in the meantime
				skipped = append(skipped, q.Name)
				continue
			}
			if r.limited {
				limited++
			}
			leveled++
			gain := r.gain
			pl := show.ProcessedLoudness{Key: q.ProcessingKey(), LUFS: r.lufs}
			g = append(g, opSetCue{id: id, f: CueFields{LevelGainDB: &gain, ProcessedLoudness: &pl}})
			continue
		}
		peakLimit := !masterLimiterActive(c.show) && q.Analysis.TruePeakDBTP != nil
		tp := 0.0
		if peakLimit {
			tp = *q.Analysis.TruePeakDBTP
		}
		gain, lim := LevelGain(target, *q.Analysis.IntegratedLUFS, tp, peakLimit)
		if lim {
			limited++
		}
		leveled++
		g = append(g, opSetCue{id: id, f: CueFields{LevelGainDB: &gain, ClearProcessedLoudness: true}})
	}
	if len(g) > 0 {
		if err := c.doLocked(g, ""); err != nil {
			return err
		}
	}
	msg := i18n.T("msg.leveled", leveled, strings.Replace(fmt.Sprintf("%g", target), "-", "−", 1))
	if limited > 0 {
		msg += i18n.T("msg.leveled_limited", limited, MaxLevelGainDB)
	}
	if len(skipped) > 0 {
		msg += i18n.T("msg.leveled_skipped", strings.Join(skipped, ", "))
		c.emit(Event{Kind: EvWarning, Message: msg})
	} else {
		c.emit(Event{Kind: EvInfo, Message: msg})
	}
	return nil
}

// SetAutoAnalyze turns automatic analysis of added cues on or off
// (app setting).
func (c *Core) SetAutoAnalyze(on bool) {
	c.mu.Lock()
	c.play.loud.auto = on
	c.mu.Unlock()
}
