package core

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Modifiche al modello come operazioni invertibili (vedi
// specs/09-rete.md#predisposizione-in-v1): ogni operazione applicata
// restituisce la propria inversa, che va nella pila di annulla. Annullare
// applica l'inversa e ne ricava l'operazione da mettere nella pila di ripeti.

// ErrInvalid indica un valore non accettabile per un campo.
var ErrInvalid = errors.New("valore non valido")

const (
	historyLimit  = 500
	coalesceAfter = 2 * time.Second
	maxVolumeDB   = 24.0
)

type op interface {
	apply(c *Core) (inverse op, err error) // con c.mu bloccato
}

type historyEntry struct {
	inv op
	key string // modifiche con la stessa chiave ravvicinate = un solo passo
	at  time.Time
}

type history struct {
	undo, redo []historyEntry
}

func (h *history) clear() { h.undo, h.redo = nil, nil }

// doLocked applica un'operazione e la registra per l'annullamento.
func (c *Core) doLocked(o op, key string) error {
	inv, err := o.apply(c)
	if err != nil {
		return err
	}
	now := time.Now()
	h := &c.hist
	if n := len(h.undo); key != "" && n > 0 && h.undo[n-1].key == key && now.Sub(h.undo[n-1].at) < coalesceAfter {
		h.undo[n-1].at = now // resta l'inversa più vecchia: si torna a prima della serie
	} else {
		h.undo = append(h.undo, historyEntry{inv: inv, key: key, at: now})
		if len(h.undo) > historyLimit {
			h.undo = slices.Delete(h.undo, 0, len(h.undo)-historyLimit)
		}
	}
	h.redo = nil
	c.changedLocked()
	return nil
}

func (c *Core) undoLocked(redo bool) error {
	from, to := &c.hist.undo, &c.hist.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return nil
	}
	e := (*from)[n-1]
	*from = (*from)[:n-1]
	inv, err := e.inv.apply(c)
	if err != nil {
		c.changedLocked()
		return fmt.Errorf("impossibile annullare: %w", err)
	}
	*to = append(*to, historyEntry{inv: inv, at: time.Now()})
	c.changedLocked()
	return nil
}

// ---------------------------------------------------------------- gruppo

// opGroup applica più operazioni in ordine; l'inversa le annulla al
// contrario. Se una fallisce, quelle già fatte vengono annullate.
type opGroup []op

func (g opGroup) apply(c *Core) (op, error) {
	inv := make(opGroup, 0, len(g))
	for _, o := range g {
		i, err := o.apply(c)
		if err != nil {
			for j := len(inv) - 1; j >= 0; j-- {
				_, _ = inv[j].apply(c)
			}
			return nil, err
		}
		inv = append(inv, i)
	}
	slices.Reverse(inv)
	return inv, nil
}

// ---------------------------------------------------------------- campi delle cue

type opSetCue struct {
	id string
	f  CueFields
}

func swapField[T any](dst *T, v *T) *T {
	if v == nil {
		return nil
	}
	old := *dst
	*dst = *v
	return &old
}

func validateFields(f CueFields) error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	nonNeg := func(v *float64) bool { return v == nil || (*v >= 0 && !math.IsNaN(*v) && !math.IsInf(*v, 0)) }
	if !nonNeg(f.FadeIn) || !nonNeg(f.FadeOut) || !nonNeg(f.Start) || !nonNeg(f.End) || !nonNeg(f.FollowOverlap) || !nonNeg(f.FollowDelay) {
		return bad("i tempi non possono essere negativi")
	}
	if f.VolumeDB != nil && (math.IsNaN(*f.VolumeDB) || *f.VolumeDB > maxVolumeDB) {
		return bad(fmt.Sprintf("volume oltre +%g dB", maxVolumeDB))
	}
	if f.FadeCurve != nil {
		if _, ok := dsp.ParseCurve(*f.FadeCurve); !ok {
			return bad("curva")
		}
	}
	if f.Follow != nil && *f.Follow != show.FollowNone && *f.Follow != show.FollowAfter && *f.Follow != show.FollowWith {
		return bad("concatenazione")
	}
	if err := validateEQ(f); err != nil {
		return err
	}
	if err := validateMIDI(f); err != nil {
		return err
	}
	if f.MIDITrigger != nil && !f.MIDITrigger.Valid() {
		return bad("trigger MIDI")
	}
	if f.TriggerMode != nil && !slices.Contains(show.TriggerModes, *f.TriggerMode) {
		return bad("comportamento del trigger")
	}
	if f.Color != nil && !slices.Contains(show.CueColors, *f.Color) {
		return bad("colore")
	}
	if f.LevelGainDB != nil && (math.IsNaN(*f.LevelGainDB) || math.Abs(*f.LevelGainDB) > 60) {
		return bad("guadagno di livellamento")
	}
	if f.Name != nil && strings.TrimSpace(*f.Name) == "" {
		return bad("il nome non può essere vuoto")
	}
	if err := validateVisual(f); err != nil {
		return err
	}
	return validateCompressor(f)
}

func (o opSetCue) apply(c *Core) (op, error) {
	q, _, _ := c.show.FindCue(o.id)
	if q == nil {
		return nil, ErrNotFound
	}
	f := o.f
	// Inizio e fine vanno controllati insieme ai valori attuali.
	start, end := q.Start, q.EndSeconds()
	if f.Start != nil {
		start = *f.Start
	}
	if f.End != nil {
		end = *f.End
	}
	if end > 0 && end <= start {
		return nil, fmt.Errorf("%w: la fine deve venire dopo l'inizio", ErrInvalid)
	}
	if q.Analysis != nil && q.Analysis.Duration > 0 && start >= q.Analysis.Duration {
		return nil, fmt.Errorf("%w: l'inizio è oltre la fine del file", ErrInvalid)
	}

	var inv CueFields
	if f.Name != nil {
		name := strings.TrimSpace(*f.Name)
		inv.Name = swapField(&q.Name, &name)
	}
	if f.Number != nil {
		n := strings.TrimSpace(*f.Number)
		inv.Number = swapField(&q.Number, &n)
	}
	if err := checkMIDI(q, f); err != nil {
		return nil, err
	}
	if err := checkMedia(q, f); err != nil {
		return nil, err
	}
	inv.Notes = swapField(&q.Notes, f.Notes)
	inv.Color = swapField(&q.Color, f.Color)
	if f.AudioFile != nil {
		old := ""
		if q.AudioFile != nil {
			old = *q.AudioFile
		}
		inv.AudioFile = &old
		if *f.AudioFile != old {
			path := *f.AudioFile
			q.AudioFile, q.Analysis = &path, nil
			if path == "" {
				q.AudioFile = nil // resta il visivo
			}
		}
	}
	applyVisual(q, f, &inv, c.show.FramingOf(q))
	applyMIDI(q, f, &inv)
	if f.VolumeDB != nil {
		v := max(*f.VolumeDB, show.MinVolumeDB)
		inv.VolumeDB = swapField(&q.VolumeDB, &v)
	}
	inv.FadeIn = swapField(&q.FadeIn, f.FadeIn)
	inv.FadeOut = swapField(&q.FadeOut, f.FadeOut)
	inv.FadeCurve = swapField(&q.FadeCurve, f.FadeCurve)
	inv.FadeOutAtEnd = swapField(&q.FadeOutAtEnd, f.FadeOutAtEnd)
	inv.Loop = swapField(&q.Loop, f.Loop)
	inv.Start = swapField(&q.Start, f.Start)
	if f.End != nil {
		old := q.EndSeconds()
		inv.End = &old
		if *f.End > 0 {
			e := *f.End
			q.End = &e
		} else {
			q.End = nil
		}
	}
	inv.Follow = swapField(&q.Follow, f.Follow)
	inv.FollowOverlap = swapField(&q.FollowOverlap, f.FollowOverlap)
	inv.FollowDelay = swapField(&q.FollowDelay, f.FollowDelay)
	inv.StopOthers = swapField(&q.StopOthers, f.StopOthers)
	inv.StopOnOtherStart = swapField(&q.StopOnOtherStart, f.StopOnOtherStart)
	if f.TriggerMode != nil {
		old := q.Mode()
		inv.TriggerMode = &old
		q.TriggerMode = *f.TriggerMode
		if q.TriggerMode == show.TriggerRestart {
			q.TriggerMode = "" // il default non si scrive nel file
		}
	}
	if f.MIDITrigger != nil || f.ClearTrigger {
		if old := q.MIDITrigger(); old != nil {
			t := *old
			inv.MIDITrigger = &t
		} else {
			inv.ClearTrigger = true
		}
		q.Trigger = nil
		if f.MIDITrigger != nil {
			t := *f.MIDITrigger
			q.Trigger = &show.Trigger{MIDI: &t}
		}
	}
	if f.LevelGainDB != nil || f.ClearLevelGain {
		if q.LevelGainDB != nil {
			old := *q.LevelGainDB
			inv.LevelGainDB = &old
		} else {
			inv.ClearLevelGain = true
		}
		q.LevelGainDB = nil
		if f.LevelGainDB != nil {
			g := *f.LevelGainDB
			q.LevelGainDB = &g
		}
	}

	applyCompressor(q, f, &inv)
	applyEQ(q, f, &inv)
	if f.ProcessedLoudness != nil || f.ClearProcessedLoudness {
		if q.ProcessedLoudness != nil {
			old := *q.ProcessedLoudness
			inv.ProcessedLoudness = &old
		} else {
			inv.ClearProcessedLoudness = true
		}
		q.ProcessedLoudness = nil
		if f.ProcessedLoudness != nil {
			pl := *f.ProcessedLoudness
			q.ProcessedLoudness = &pl
		}
	}

	c.play.cueEditedLocked(q, f)
	if f.AudioFile != nil || f.Start != nil || f.End != nil || f.visualMediaEdited() {
		c.play.loud.autoLocked(q)
	}
	return opSetCue{id: o.id, f: inv}, nil
}

// fieldsKey descrive quali campi cambiano (per accorpare le modifiche).
func fieldsKey(ids []string, f CueFields) string {
	var b strings.Builder
	b.WriteString("set:")
	b.WriteString(strings.Join(ids, ","))
	b.WriteByte(':')
	for _, x := range []struct {
		name string
		set  bool
	}{
		{"name", f.Name != nil}, {"number", f.Number != nil}, {"notes", f.Notes != nil},
		{"color", f.Color != nil}, {"file", f.AudioFile != nil}, {"vol", f.VolumeDB != nil},
		{"fin", f.FadeIn != nil}, {"fout", f.FadeOut != nil}, {"curve", f.FadeCurve != nil},
		{"atend", f.FadeOutAtEnd != nil}, {"loop", f.Loop != nil}, {"start", f.Start != nil},
		{"end", f.End != nil}, {"follow", f.Follow != nil}, {"overlap", f.FollowOverlap != nil}, {"delay", f.FollowDelay != nil},
		{"level", f.LevelGainDB != nil || f.ClearLevelGain},
		{"comp", f.CompEnabled != nil || f.Compressor != nil || f.ClearCompressor},
		{"cthr", f.CompThresholdDB != nil}, {"crat", f.CompRatio != nil}, {"catk", f.CompAttackMS != nil},
		{"crel", f.CompReleaseMS != nil}, {"cknee", f.CompKneeDB != nil}, {"cmk", f.CompMakeupDB != nil},
		{"vfile", f.VisualFile != nil || f.ClearVisual || f.Visual != nil}, {"vout", f.VisualOutput != nil},
		{"vfit", f.VisualFit != nil}, {"idur", f.ImageDuration != nil || f.ClearImageDuration},
		{"vaudio", f.UseVideoAudio != nil},
		{"mch", f.MIDIChannel != nil}, {"mnum", f.MIDINumber != nil}, {"mval", f.MIDIValue != nil},
		{"moff", f.MIDINoteOffAfter != nil},
		{"sdur", f.SlideDuration != nil}, {"sxf", f.SlideCrossfade != nil}, {"sloop", f.SlideLoop != nil},
		{"vx", f.VisualX != nil}, {"vy", f.VisualY != nil}, {"vzoom", f.VisualZoom != nil}, {"vbright", f.Brightness != nil},
		{"xothers", f.StopOthers != nil}, {"xonother", f.StopOnOtherStart != nil},
		{"trig", f.MIDITrigger != nil || f.ClearTrigger}, {"tmode", f.TriggerMode != nil},
		{"eq", f.EQEnabled != nil || f.EQ != nil || f.ClearEQ}, {fmt.Sprintf("eqb%d", derefInt(f.EQBand)), f.EQBand != nil},
	} {
		if x.set {
			b.WriteString(x.name)
			b.WriteByte(',')
		}
	}
	return b.String()
}

func (c *Core) updateCuesLocked(x UpdateCues) error {
	if err := validateFields(x.Fields); err != nil {
		return err
	}
	g := make(opGroup, 0, len(x.IDs))
	for _, id := range x.IDs {
		g = append(g, opSetCue{id: id, f: x.Fields})
	}
	// Coalescenza solo per i campi a regolazione continua: un cambio di
	// colore o di file resta un passo a sé.
	key := ""
	f := x.Fields
	if f.AudioFile == nil && f.Color == nil && f.Loop == nil && f.FadeOutAtEnd == nil && f.FadeCurve == nil &&
		f.VisualFile == nil && !f.ClearVisual && f.VisualOutput == nil && f.VisualFit == nil && !f.ClearImageDuration &&
		f.UseVideoAudio == nil && f.StopOthers == nil && f.StopOnOtherStart == nil && !f.ClearFraming &&
		f.SlideshowFolder == nil && f.SlideLoop == nil && f.MIDIType == nil && !f.ClearMIDINoteOff && f.MIDIOut == nil {
		key = fieldsKey(x.IDs, f)
	}
	return c.doLocked(g, key)
}

// ---------------------------------------------------------------- inserimento e rimozione di cue

type opInsertCues struct {
	colID string
	index int // -1 = in fondo
	cues  []*show.Cue
}

func (o opInsertCues) apply(c *Core) (op, error) {
	col, _ := c.show.Collection(o.colID)
	if col == nil {
		return nil, ErrNotFound
	}
	at := o.index
	if at < 0 || at > len(col.Cues) {
		at = len(col.Cues)
	}
	ids := make([]string, len(o.cues))
	added := make([]*show.Cue, len(o.cues))
	for i, q := range o.cues {
		added[i] = q.Clone()
		ids[i] = q.ID
	}
	col.Cues = slices.Insert(col.Cues, at, added...)
	for _, q := range added {
		c.play.prepareLocked(q)
		c.play.loud.autoLocked(q)
	}
	return opDeleteCues{ids: ids}, nil
}

type opDeleteCues struct{ ids []string }

func (o opDeleteCues) apply(c *Core) (op, error) {
	inv := opGroup{}
	for _, id := range o.ids {
		q, col, i := c.show.FindCue(id)
		if q == nil {
			continue
		}
		c.play.cutCueLocked(id)
		c.play.forgetLocked(id)
		inv = append(inv, opInsertCues{colID: col.ID, index: i, cues: []*show.Cue{q.Clone()}})
		col.Cues = slices.Delete(col.Cues, i, i+1)
	}
	slices.Reverse(inv) // si reinseriscono al contrario, così gli indici tornano giusti
	return inv, nil
}

// ---------------------------------------------------------------- spostamenti

type opMoveCue struct {
	id, colID string
	index     int // posizione dopo averla tolta dalla collezione di origine
}

func (o opMoveCue) apply(c *Core) (op, error) {
	q, from, i := c.show.FindCue(o.id)
	if q == nil {
		return nil, ErrNotFound
	}
	to, _ := c.show.Collection(o.colID)
	if to == nil {
		return nil, ErrNotFound
	}
	from.Cues = slices.Delete(from.Cues, i, i+1)
	at := min(max(o.index, 0), len(to.Cues))
	to.Cues = slices.Insert(to.Cues, at, q)
	return opMoveCue{id: o.id, colID: from.ID, index: i}, nil
}

func (c *Core) moveCuesLocked(ids []string, delta int) error {
	if len(ids) == 0 || delta == 0 {
		return nil
	}
	_, col, _ := c.show.FindCue(ids[0])
	if col == nil {
		return ErrNotFound
	}
	idx := []int{}
	for _, id := range ids {
		if i := col.IndexOf(id); i >= 0 && !slices.Contains(idx, i) {
			idx = append(idx, i)
		}
	}
	sort.Ints(idx)
	if delta < 0 {
		delta = max(delta, -idx[0])
	} else {
		delta = min(delta, len(col.Cues)-1-idx[len(idx)-1])
		slices.Reverse(idx)
	}
	if delta == 0 {
		return nil
	}
	g := make(opGroup, 0, len(idx))
	for _, i := range idx {
		g = append(g, opMoveCue{id: col.Cues[i].ID, colID: col.ID, index: i + delta})
	}
	return c.doLocked(g, "")
}

// ---------------------------------------------------------------- collezioni

type opInsertCollection struct {
	index int
	col   *show.Collection
}

func (o opInsertCollection) apply(c *Core) (op, error) {
	col := o.col.Clone()
	at := min(max(o.index, 0), len(c.show.Collections))
	c.show.Collections = slices.Insert(c.show.Collections, at, col)
	for _, q := range col.Cues {
		c.play.prepareLocked(q)
	}
	return opDeleteCollection{id: col.ID}, nil
}

type opDeleteCollection struct{ id string }

func (o opDeleteCollection) apply(c *Core) (op, error) {
	col, i := c.show.Collection(o.id)
	if col == nil {
		return nil, ErrNotFound
	}
	saved := col.Clone()
	for _, q := range col.Cues {
		c.play.cutCueLocked(q.ID)
		c.play.forgetLocked(q.ID)
	}
	c.show.Collections = slices.Delete(c.show.Collections, i, i+1)
	return opInsertCollection{index: i, col: saved}, nil
}

type opRenameCollection struct{ id, name string }

func (o opRenameCollection) apply(c *Core) (op, error) {
	col, _ := c.show.Collection(o.id)
	if col == nil {
		return nil, ErrNotFound
	}
	old := col.Name
	col.Name = strings.TrimSpace(o.name)
	return opRenameCollection{id: o.id, name: old}, nil
}

type opSetCollectionBackground struct {
	id string
	bg *show.CollectionBackground
}

func (o opSetCollectionBackground) apply(c *Core) (op, error) {
	col, _ := c.show.Collection(o.id)
	if col == nil {
		return nil, ErrNotFound
	}
	old := col.Background
	col.Background = o.bg
	return opSetCollectionBackground{id: o.id, bg: old}, nil
}

type opMoveCollection struct {
	id    string
	index int
}

func (o opMoveCollection) apply(c *Core) (op, error) {
	_, i := c.show.Collection(o.id)
	if i < 0 {
		return nil, ErrNotFound
	}
	j := min(max(o.index, 0), len(c.show.Collections)-1)
	moveItem(c.show.Collections, i, j-i)
	return opMoveCollection{id: o.id, index: i}, nil
}

// ---------------------------------------------------------------- incolla

func (c *Core) pasteCuesLocked(x PasteCues) error {
	col, _ := c.show.Collection(x.CollectionID)
	if col == nil {
		return ErrNotFound
	}
	at := len(col.Cues)
	if x.AfterCueID != "" {
		if i := col.IndexOf(x.AfterCueID); i >= 0 {
			at = i + 1
		}
	}
	// I numeri liberi si calcolano su una collezione di prova che cresce
	// man mano, così due cue incollate insieme non prendono lo stesso numero.
	probe := &show.Collection{Cues: slices.Clone(col.Cues)}
	cues := make([]*show.Cue, 0, len(x.Cues))
	for i := range x.Cues {
		q := (&x.Cues[i]).Clone()
		if q.ID == "" || c.idInUseLocked(q.ID) || slices.ContainsFunc(cues, func(o *show.Cue) bool { return o.ID == q.ID }) {
			q.ID = show.NewID()
		}
		if q.Number == "" || probe.HasNumber(q.Number) {
			q.Number = probe.NextNumber()
		}
		probe.Cues = append(probe.Cues, q)
		cues = append(cues, q)
	}
	if len(cues) == 0 {
		return nil
	}
	return c.doLocked(opInsertCues{colID: col.ID, index: at, cues: cues}, "")
}

func (c *Core) idInUseLocked(id string) bool {
	q, _, _ := c.show.FindCue(id)
	return q != nil
}

// ---------------------------------------------------------------- impostazioni dello show

type opSetSettings struct{ f ShowSettingsFields }

func (o opSetSettings) apply(c *Core) (op, error) {
	f := o.f
	if v := f.LoudnessTargetLUFS; v != nil && !(*v >= MinTargetLUFS && *v <= MaxTargetLUFS) {
		return nil, fmt.Errorf("%w: il target va da %g a %g LUFS", ErrInvalid, MinTargetLUFS, MaxTargetLUFS)
	}
	for _, v := range []*float64{f.PanicFade, f.DefaultFadeIn, f.DefaultFadeOut} {
		if v != nil && !(*v >= 0 && *v <= 60) {
			return nil, fmt.Errorf("%w: i tempi vanno da 0 a 60 s", ErrInvalid)
		}
	}
	s := &c.show.Settings
	inv := opSetSettings{f: ShowSettingsFields{
		LoudnessTargetLUFS: swapField(&s.LoudnessTargetLUFS, f.LoudnessTargetLUFS),
		PanicFade:          swapField(&s.PanicFade, f.PanicFade),
		DefaultFadeIn:      swapField(&s.DefaultFadeIn, f.DefaultFadeIn),
		DefaultFadeOut:     swapField(&s.DefaultFadeOut, f.DefaultFadeOut),
		Limiter:            swapField(&s.Outputs.Main.Limiter, f.Limiter),
		PreviewLimiter:     swapField(&s.Outputs.Preview.Limiter, f.PreviewLimiter),
	}}
	if f.Limiter != nil || f.PreviewLimiter != nil {
		c.applyMasterLocked()
	}
	return inv, nil
}

// opSetPresets sostituisce i preset dello show (compressore o EQ).
type opSetPresets struct {
	comp *[]show.CompPreset
	eq   *[]show.EQPreset
}

func (o opSetPresets) apply(c *Core) (op, error) {
	s := &c.show.Settings
	var inv opSetPresets
	if o.comp != nil {
		old := slices.Clone(s.CompPresets)
		inv.comp = &old
		s.CompPresets = slices.Clone(*o.comp)
	}
	if o.eq != nil {
		old := slices.Clone(s.EQPresets)
		inv.eq = &old
		s.EQPresets = slices.Clone(*o.eq)
	}
	return inv, nil
}

func derefInt(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}
