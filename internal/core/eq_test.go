package core

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

func TestEQFields(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addTones(t, c, 2)
	band, db := 5, 4.0
	// Una banda su una cue senza EQ lo crea acceso e piatto.
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{EQBand: &band, EQBandDB: &db}}); err != nil {
		t.Fatal(err)
	}
	q := cue(c, ids[0])
	if q.EQ == nil || !q.EQ.Enabled || q.EQ.GainsDB[5] != 4 || q.EQ.GainsDB[4] != 0 || !q.EQ.Active() {
		t.Fatalf("EQ: %+v", q.EQ)
	}
	// Bande diverse su più cue restano diverse.
	band2, db2 := 0, -6.0
	_ = c.Execute(UpdateCues{IDs: ids[1:], Fields: CueFields{EQBand: &band2, EQBandDB: &db2}})
	if g := cue(c, ids[1]).EQ.GainsDB; g[0] != -6 || g[5] != 4 {
		t.Fatalf("seconda cue: %v", g)
	}
	// Valori non validi.
	big, bad := 13.0, 10
	for _, f := range []CueFields{{EQBand: &band, EQBandDB: &big}, {EQBand: &bad, EQBandDB: &db}, {EQBand: &band}} {
		if err := c.Execute(UpdateCues{IDs: ids, Fields: f}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("non valido accettato: %+v", f)
		}
	}
	// Incolla l'EQ intero su entrambe, poi annulla.
	paste := show.EQ{Enabled: true, GainsDB: [10]float64{1, 2, 3}}
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{EQ: &paste}})
	if *cue(c, ids[0]).EQ != paste || *cue(c, ids[1]).EQ != paste {
		t.Fatal("incolla")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[1]).EQ.GainsDB[0] != -6 {
		t.Fatal("annulla dell'incolla")
	}
	// A caldo: cambiare l'EQ di una cue che suona non blocca nulla.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	off := false
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQEnabled: &off}})
	render(eng, 0.1)
	if cue(c, ids[0]).EQ.Active() {
		t.Fatal("spento")
	}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{ClearEQ: true}})
	if cue(c, ids[0]).EQ != nil {
		t.Fatal("tolto")
	}
}

func TestShowPresets(t *testing.T) {
	c, _ := newTestCore(t)
	comp := show.Compressor{ThresholdDB: -15, Ratio: 4, AttackMS: 5, ReleaseMS: 200, KneeDB: 3, MakeupDB: 2}
	if err := c.Execute(SaveCompressorPreset{Name: " Voce ", Compressor: comp}); err != nil {
		t.Fatal(err)
	}
	comp.Ratio = 6
	_ = c.Execute(SaveCompressorPreset{Name: "voce", Compressor: comp}) // stesso nome: sostituisce
	ps := c.Snapshot().Show.Settings.CompPresets
	if len(ps) != 1 || ps[0].Name != "voce" || ps[0].Compressor.Ratio != 6 || !ps[0].Compressor.Enabled {
		t.Fatalf("preset: %+v", ps)
	}
	_ = c.Execute(SaveEQPreset{Name: "Sala piccola", EQ: show.EQ{GainsDB: [10]float64{-3}}})
	if eq := c.Snapshot().Show.Settings.EQPresets; len(eq) != 1 || !eq[0].EQ.Enabled {
		t.Fatalf("preset EQ: %+v", eq)
	}
	if err := c.Execute(SaveEQPreset{Name: " "}); !errors.Is(err, ErrInvalid) {
		t.Fatal("nome vuoto")
	}
	_ = c.Execute(RemovePreset{Name: "Sala piccola", EQ: true})
	if len(c.Snapshot().Show.Settings.EQPresets) != 0 {
		t.Fatal("eliminato")
	}
	_ = c.Execute(Undo{})
	if len(c.Snapshot().Show.Settings.EQPresets) != 1 {
		t.Fatal("annulla dell'eliminazione")
	}
	if !c.Snapshot().Dirty {
		t.Fatal("i preset sono modifiche allo show")
	}
	_ = c.Execute(SetSceneMode{On: true})
	if err := c.Execute(SaveCompressorPreset{Name: "x", Compressor: comp}); !errors.Is(err, ErrLocked) {
		t.Fatal("bloccato in scena")
	}
}

func TestLevelThroughEQ(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 2)
	// +6 dB su tutte le bande: il tono esce più di 6 dB più forte (le bande
	// vicine si sommano), quindi serve più di 6 dB di guadagno in meno.
	eq := show.EQ{Enabled: true}
	for i := range eq.GainsDB {
		eq.GainsDB[i] = 6
	}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQ: &eq}})
	events := c.Subscribe()
	_ = c.Execute(LevelCues{IDs: ids})
	waitEvent(t, events, EvInfo)
	ev := waitEvent(t, events, EvInfo)
	if !strings.Contains(ev.Message, "livellate 2 cue") {
		t.Fatalf("messaggio: %q", ev.Message)
	}
	plain, eqd := *cue(c, ids[1]).LevelGainDB, *cue(c, ids[0]).LevelGainDB
	if d := plain - eqd; d < 6 || d > 11 {
		t.Fatalf("guadagno con EQ %v, senza %v", eqd, plain)
	}
	q := cue(c, ids[0])
	if pl := q.ProcessedLoudness; pl == nil || math.Abs(pl.LUFS+16) > 0.2 || pl.Key != q.ProcessingKey() {
		t.Fatalf("loudness elaborato: %+v", pl)
	}
	// Cambiando l'EQ la chiave non corrisponde più.
	band, db := 0, 0.0
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQBand: &band, EQBandDB: &db}})
	if q := cue(c, ids[0]); q.ProcessedLoudness.Key == q.ProcessingKey() {
		t.Fatal("chiave vecchia dopo la modifica")
	}
}
