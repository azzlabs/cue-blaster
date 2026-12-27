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
// caso il livellamento non limita il guadagno sul true peak.
func masterLimiterActive(s *show.Show) bool { return s.Settings.Outputs.Main.Limiter }

// AnalysisProgress è l'avanzamento delle analisi loudness in corso.
type AnalysisProgress struct {
	Done, Total int
}

type loudJob struct {
	cueID, path string
	start, end  float64
	size        int64
	mtime, key  string

	// Ricerca del guadagno attraverso l'elaborazione (proc): EQ e/o
	// compressore.
	proc        bool
	comp        *dsp.CompParams
	eq          *dsp.EQGains
	target, raw float64
	req         *levelReq
	gen         int
}

// levelReq è una richiesta di livellamento: aspetta le misure del file, poi
// cerca il guadagno delle cue con compressore, e applica tutto insieme.
type levelReq struct {
	ids      []string
	launched bool                  // ricerche col compressore avviate
	waiting  int                   // ricerche in corso
	comp     map[string]compResult // cueID → guadagno trovato
}

type compResult struct {
	gain    float64
	lufs    float64 // loudness misurato attraverso l'elaborazione, con gain
	limited bool
	ok      bool
	key     string // stato della cue quando è partita la ricerca
}

// analyzer misura il loudness in background (un worker per CPU, max 4).
type analyzer struct {
	c        *Core
	jobs     chan loudJob
	pending  map[string]string // cueID → chiave del job di misura in coda (con c.mu)
	compBusy map[string]int    // cueID → ricerche col compressore in corso
	gen      int               // cambia a ogni reset: i risultati vecchi si scartano
	done     int
	total    int
	auto     bool        // analisi automatica delle cue aggiunte o modificate
	levels   []*levelReq // richieste di livellamento in corso
}

func newAnalyzer(c *Core, quit <-chan struct{}) *analyzer {
	a := &analyzer{c: c, jobs: make(chan loudJob, 4096), pending: map[string]string{}, compBusy: map[string]int{}, auto: true}
	for range min(runtime.NumCPU(), 4) {
		go a.worker(quit)
	}
	return a
}

func measured(q *show.Cue) bool { return q.LoudnessMeasured() }

// requestLocked mette in coda la misura della cue (se force, anche se ne ha
// già una valida). Restituisce true se la misura è in coda.
func (a *analyzer) requestLocked(q *show.Cue, force bool) bool {
	path, stamp := a.c.play.audioFileLocked(q)
	if path == "" || (!force && measured(q)) {
		return false
	}
	size, mtime, ok := fileStamp(stamp)
	if !ok || a.c.play.damagedLocked(path) != nil { // un file danneggiato non si rimisura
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
	clear(a.compBusy)
	a.gen++
	a.done, a.total = 0, 0
	a.levels = nil
}

func (a *analyzer) idleLocked() bool { return len(a.pending) == 0 && len(a.compBusy) == 0 }

// compKey descrive ciò da cui dipende il guadagno trovato attraverso il
// compressore: se cambia durante la ricerca, il risultato non vale più.
func (a *analyzer) compKey(q *show.Cue) string {
	file, _ := a.c.play.audioFileLocked(q)
	return fmt.Sprintf("%s|%s", file, q.ProcessingKey())
}

// requestCompLocked mette in coda la ricerca del guadagno di livellamento
// attraverso il compressore della cue.
func (a *analyzer) requestCompLocked(q *show.Cue, req *levelReq, target float64) {
	path, _ := a.c.play.audioFileLocked(q)
	j := loudJob{cueID: q.ID, path: path, start: q.Start, end: q.EndSeconds(),
		proc: true, comp: compParams(q), eq: eqGains(q), target: target, raw: *q.Analysis.IntegratedLUFS, req: req, gen: a.gen, key: a.compKey(q)}
	select {
	case a.jobs <- j:
		a.compBusy[q.ID]++
		a.total++
		req.waiting++
	default: // coda piena: la cue resta senza livellamento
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
					slog.Warn("livellamento col compressore", "file", j.path, "err", err)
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
				// Con un tempo massimo: un file danneggiato che il decoder legge
				// a fatica non deve fermare l'analisi delle altre cue.
				err = withBudget(quit, measureBudget(j.size), func(stop <-chan struct{}) error {
					var err error
					r, err = loudness.MeasureFile(j.path, j.start, j.end, stop)
					return err
				})
				if errors.Is(err, loudness.ErrStopped) {
					return
				}
				if err != nil {
					slog.Warn("analisi loudness", "file", j.path, "err", err)
					a.markDamaged(j, err)
				}
			}
			a.finish(j, r, current && err == nil)
		}
	}
}

// measureBudget è il tempo massimo di una misura: 20 s più 1 s per MB. Un file
// sano si decodifica molto più in fretta (decine di volte il tempo reale).
func measureBudget(size int64) time.Duration {
	return 20*time.Second + time.Duration(size>>20)*time.Second
}

// withBudget esegue f con un canale di stop che si chiude all'uscita
// dell'app (quit) o allo scadere di budget. Se il tempo scade restituisce
// errSlowFile; se f non torna nemmeno dopo lo stop (decoder bloccato dentro
// una lettura) la si abbandona.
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

// markDamaged segna il file della misura se l'errore indica un danno, e lo
// segnala.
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
			c.version++ // è una cache: non rende lo show "modificato"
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
	if j.gen != a.gen { // show cambiato nel frattempo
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

// Ricerca del guadagno attraverso il compressore.
const (
	compSearchPasses    = 4
	compSearchTolerance = 0.05 // LU
)

// levelThroughProcessing cerca il guadagno (prima di EQ e compressore) che
// porta il loudness del segnale elaborato al target. Il compressore rende la
// relazione non lineare (la pendenza sta tra 1/ratio e 1): si parte dalla
// stima sul file grezzo e si corregge con il metodo delle secanti.
// Restituisce anche il loudness misurato con il guadagno trovato.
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
			err = errors.New("nessun loudness misurabile")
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
		if next == g { // al massimo (o al minimo): più di così non si può
			break
		}
		prevG, prevL, havePrev = g, l, true
		g = next
		if l, err = measure(g); err != nil {
			return 0, 0, false, err
		}
	}
	limited = g >= MaxLevelGainDB && l < j.target-compSearchTolerance
	// Il guadagno si arrotonda al decimo: il loudness misurato segue.
	rounded := math.Round(g*10) / 10
	return rounded, l + (rounded - g), limited, nil
}

// progressLocked restituisce l'avanzamento delle analisi.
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
// analizzate, quelle con compressore acceso vengono livellate misurando il
// segnale compresso; il livellamento si applica (in un solo passo di
// annulla) quando tutto è pronto.
func (c *Core) levelLocked(ids []string) error {
	// Le cue senza audio (immagini) non si livellano.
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
		c.emit(Event{Kind: EvInfo, Message: fmt.Sprintf("analisi di %d cue prima del livellamento…", max(waiting, req.waiting))})
	}
	return nil
}

// checkLevelsLocked fa avanzare le richieste di livellamento: a misure del
// file pronte avvia le ricerche col compressore, a ricerche finite applica.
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
			a.c.emit(Event{Kind: EvWarning, Message: "livellamento annullato: " + ErrLocked.Error()})
			continue
		}
		if err := a.c.applyLevelLocked(req.ids, req.comp); err != nil {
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
			if !ok || !r.ok || r.key != c.play.loud.compKey(q) { // ricerca fallita o cue cambiata nel frattempo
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
	msg := fmt.Sprintf("livellate %d cue a %s LUFS", leveled, strings.Replace(fmt.Sprintf("%g", target), "-", "−", 1))
	if limited > 0 {
		msg += fmt.Sprintf(" (%d limitate dal picco o dal massimo di +%g dB)", limited, MaxLevelGainDB)
	}
	if len(skipped) > 0 {
		msg += fmt.Sprintf("; senza misura (silenzio, troppo corte, file illeggibili o modificate durante l'analisi): %s", strings.Join(skipped, ", "))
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
