package core

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Compressore per cue (vedi specs/06-dinamica-livellamento.md#compressore-per-cue).

// DefaultCompressor è il compressore di una cue appena attivato.
func DefaultCompressor() show.Compressor {
	return show.Compressor{Enabled: true, ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150, KneeDB: 6}
}

// CompressorPreset è un preset dell'inspector: imposta tutto tranne il
// makeup e lo stato acceso/spento.
type CompressorPreset struct {
	Key                                             string // chiave di traduzione: compressor.preset.<Key>
	ThresholdDB, Ratio, AttackMS, ReleaseMS, KneeDB float64
}

// CompressorPresets sono i preset proposti nell'inspector.
var CompressorPresets = []CompressorPreset{
	{Key: "light", ThresholdDB: -12, Ratio: 2, AttackMS: 10, ReleaseMS: 150, KneeDB: 6},
	{Key: "voice", ThresholdDB: -20, Ratio: 3, AttackMS: 10, ReleaseMS: 150, KneeDB: 6},
	{Key: "contain", ThresholdDB: -10, Ratio: 6, AttackMS: 2, ReleaseMS: 150, KneeDB: 6},
}

// Fields restituisce i campi di una modifica che applica il preset.
func (p CompressorPreset) Fields() CueFields {
	return CueFields{CompThresholdDB: &p.ThresholdDB, CompRatio: &p.Ratio, CompAttackMS: &p.AttackMS,
		CompReleaseMS: &p.ReleaseMS, CompKneeDB: &p.KneeDB}
}

// Matches dice se il compressore ha i valori del preset.
func (p CompressorPreset) Matches(c *show.Compressor) bool {
	return c != nil && c.ThresholdDB == p.ThresholdDB && c.Ratio == p.Ratio && c.AttackMS == p.AttackMS &&
		c.ReleaseMS == p.ReleaseMS && c.KneeDB == p.KneeDB
}

// Limiti dei parametri.
var compRanges = []struct {
	name     string
	min, max float64
	get      func(CueFields) *float64
}{
	{"soglia", -60, 0, func(f CueFields) *float64 { return f.CompThresholdDB }},
	{"rapporto", 1, dsp.MaxRatio, func(f CueFields) *float64 { return f.CompRatio }},
	{"attacco", 0.1, 200, func(f CueFields) *float64 { return f.CompAttackMS }},
	{"rilascio", 10, 2000, func(f CueFields) *float64 { return f.CompReleaseMS }},
	{"ginocchio", 0, 24, func(f CueFields) *float64 { return f.CompKneeDB }},
	{"makeup", 0, 24, func(f CueFields) *float64 { return f.CompMakeupDB }},
}

func validateCompressor(f CueFields) error {
	for _, r := range compRanges {
		if v := r.get(f); v != nil && !(*v >= r.min && *v <= r.max) {
			return fmt.Errorf("%w: %s del compressore da %g a %g", ErrInvalid, r.name, r.min, r.max)
		}
	}
	if c := f.Compressor; c != nil {
		g := CueFields{CompThresholdDB: &c.ThresholdDB, CompRatio: &c.Ratio, CompAttackMS: &c.AttackMS,
			CompReleaseMS: &c.ReleaseMS, CompKneeDB: &c.KneeDB, CompMakeupDB: &c.MakeupDB}
		return validateCompressor(g)
	}
	return nil
}

// compressorEdited dice se la modifica tocca il compressore.
func (f CueFields) compressorEdited() bool {
	return f.Compressor != nil || f.ClearCompressor || f.CompEnabled != nil || f.CompThresholdDB != nil ||
		f.CompRatio != nil || f.CompAttackMS != nil || f.CompReleaseMS != nil || f.CompKneeDB != nil ||
		f.CompMakeupDB != nil
}

// applyCompressor applica a q i campi del compressore e restituisce
// l'inverso (per l'annulla).
func applyCompressor(q *show.Cue, f CueFields, inv *CueFields) {
	if !f.compressorEdited() {
		return
	}
	if q.Compressor != nil {
		old := *q.Compressor
		inv.Compressor = &old
	} else {
		inv.ClearCompressor = true
	}
	switch {
	case f.ClearCompressor:
		q.Compressor = nil
		return
	case f.Compressor != nil:
		c := *f.Compressor
		q.Compressor = &c
	case q.Compressor == nil:
		c := DefaultCompressor()
		q.Compressor = &c
	}
	c := q.Compressor
	for _, x := range []struct {
		dst *float64
		v   *float64
	}{{&c.ThresholdDB, f.CompThresholdDB}, {&c.Ratio, f.CompRatio}, {&c.AttackMS, f.CompAttackMS},
		{&c.ReleaseMS, f.CompReleaseMS}, {&c.KneeDB, f.CompKneeDB}, {&c.MakeupDB, f.CompMakeupDB}} {
		if x.v != nil {
			*x.dst = *x.v
		}
	}
	if f.CompEnabled != nil {
		c.Enabled = *f.CompEnabled
	}
}

// compParams restituisce i parametri del compressore attivo della cue (nil
// se non c'è o è spento).
func compParams(q *show.Cue) *dsp.CompParams {
	c := q.Compressor
	if c == nil || !c.Enabled {
		return nil
	}
	return &dsp.CompParams{ThresholdDB: c.ThresholdDB, Ratio: c.Ratio, AttackMS: c.AttackMS,
		ReleaseMS: c.ReleaseMS, KneeDB: c.KneeDB, MakeupDB: c.MakeupDB}
}

// compActive dice se la cue ha un compressore acceso.
func compActive(q *show.Cue) bool { return q.Compressor != nil && q.Compressor.Enabled }

// ---------------------------------------------------------------- EQ grafico

// validateEQ controlla i campi dell'EQ.
func validateEQ(f CueFields) error {
	if f.EQBand != nil && (*f.EQBand < 0 || *f.EQBand >= show.EQBandCount) {
		return fmt.Errorf("%w: banda dell'EQ", ErrInvalid)
	}
	if (f.EQBand == nil) != (f.EQBandDB == nil) {
		return fmt.Errorf("%w: banda e guadagno dell'EQ vanno insieme", ErrInvalid)
	}
	inRange := func(v float64) bool { return v >= -dsp.EQMaxDB && v <= dsp.EQMaxDB }
	if f.EQBandDB != nil && !inRange(*f.EQBandDB) {
		return fmt.Errorf("%w: le bande dell'EQ vanno da %g a +%g dB", ErrInvalid, -dsp.EQMaxDB, dsp.EQMaxDB)
	}
	if f.EQ != nil {
		for _, v := range f.EQ.GainsDB {
			if !inRange(v) {
				return fmt.Errorf("%w: le bande dell'EQ vanno da %g a +%g dB", ErrInvalid, -dsp.EQMaxDB, dsp.EQMaxDB)
			}
		}
	}
	return nil
}

func (f CueFields) eqEdited() bool {
	return f.EQEnabled != nil || f.EQBand != nil || f.EQ != nil || f.ClearEQ
}

// applyEQ applica a q i campi dell'EQ e scrive l'inverso in inv.
func applyEQ(q *show.Cue, f CueFields, inv *CueFields) {
	if !f.eqEdited() {
		return
	}
	if q.EQ != nil {
		old := *q.EQ
		inv.EQ = &old
	} else {
		inv.ClearEQ = true
	}
	switch {
	case f.ClearEQ:
		q.EQ = nil
		return
	case f.EQ != nil:
		e := *f.EQ
		q.EQ = &e
	case q.EQ == nil:
		q.EQ = &show.EQ{Enabled: true}
	}
	if f.EQBand != nil {
		q.EQ.GainsDB[*f.EQBand] = math.Round(*f.EQBandDB*10) / 10
	}
	if f.EQEnabled != nil {
		q.EQ.Enabled = *f.EQEnabled
	}
}

// eqGains restituisce i guadagni dell'EQ attivo della cue (nil se spento o
// piatto).
func eqGains(q *show.Cue) *dsp.EQGains {
	if !q.EQ.Active() {
		return nil
	}
	g := dsp.EQGains(q.EQ.GainsDB)
	return &g
}

// processingActive dice se la cue ha EQ o compressore attivi.
func processingActive(q *show.Cue) bool { return compActive(q) || q.EQ.Active() }

// EQPreset è un preset di EQ proposto nell'inspector.
type EQPreset struct {
	Key     string // chiave di traduzione: eq.preset.<Key>
	GainsDB [show.EQBandCount]float64
}

// EQPresets sono i preset di EQ proposti nell'inspector.
var EQPresets = []EQPreset{
	{Key: "flat"},
	{Key: "lowcut", GainsDB: [10]float64{-12, -9, -4}},
	{Key: "voice", GainsDB: [10]float64{-12, -8, -3, 0, 0, 1, 3, 3, 1, 0}},
	{Key: "bright", GainsDB: [10]float64{0, 0, 0, 0, 0, 0, 1, 2, 3, 4}},
	{Key: "warm", GainsDB: [10]float64{0, 2, 2, 1, 0, 0, -1, -2, -2, -2}},
}

// ---------------------------------------------------------------- preset dello show

func (c *Core) saveCompPresetLocked(x SaveCompressorPreset) error {
	name := strings.TrimSpace(x.Name)
	if name == "" {
		return fmt.Errorf("%w: il preset deve avere un nome", ErrInvalid)
	}
	list := slices.Clone(c.show.Settings.CompPresets)
	p := show.CompPreset{Name: name, Compressor: x.Compressor}
	p.Compressor.Enabled = true
	if i := slices.IndexFunc(list, func(p show.CompPreset) bool { return strings.EqualFold(p.Name, name) }); i >= 0 {
		list[i] = p
	} else {
		list = append(list, p)
	}
	return c.doLocked(opSetPresets{comp: &list}, "")
}

func (c *Core) saveEQPresetLocked(x SaveEQPreset) error {
	name := strings.TrimSpace(x.Name)
	if name == "" {
		return fmt.Errorf("%w: il preset deve avere un nome", ErrInvalid)
	}
	if err := validateEQ(CueFields{EQ: &x.EQ}); err != nil {
		return err
	}
	list := slices.Clone(c.show.Settings.EQPresets)
	p := show.EQPreset{Name: name, EQ: x.EQ}
	p.EQ.Enabled = true
	if i := slices.IndexFunc(list, func(p show.EQPreset) bool { return strings.EqualFold(p.Name, name) }); i >= 0 {
		list[i] = p
	} else {
		list = append(list, p)
	}
	return c.doLocked(opSetPresets{eq: &list}, "")
}

func (c *Core) removePresetLocked(x RemovePreset) error {
	if x.EQ {
		list := slices.DeleteFunc(slices.Clone(c.show.Settings.EQPresets), func(p show.EQPreset) bool { return p.Name == x.Name })
		if len(list) == len(c.show.Settings.EQPresets) {
			return ErrNotFound
		}
		return c.doLocked(opSetPresets{eq: &list}, "")
	}
	list := slices.DeleteFunc(slices.Clone(c.show.Settings.CompPresets), func(p show.CompPreset) bool { return p.Name == x.Name })
	if len(list) == len(c.show.Settings.CompPresets) {
		return ErrNotFound
	}
	return c.doLocked(opSetPresets{comp: &list}, "")
}
