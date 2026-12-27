package core

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

func TestCompressorEditsAndUndo(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 2)

	// A parameter on a cue without a compressor creates it with the defaults.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{CompRatio: ptr(4.0)}})
	q := cue(c, ids[0])
	want := DefaultCompressor()
	want.Ratio = 4
	if q.Compressor == nil || *q.Compressor != want {
		t.Fatalf("compressore creato: %+v", q.Compressor)
	}
	if compParams(q) == nil || compParams(q).Ratio != 4 {
		t.Fatal("parametri per il motore")
	}

	// On several cues only the given field changes.
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{CompThresholdDB: ptr(-30.0)}})
	if a, b := cue(c, ids[0]).Compressor, cue(c, ids[1]).Compressor; a.Ratio != 4 || b.Ratio != 3 ||
		a.ThresholdDB != -30 || b.ThresholdDB != -30 {
		t.Fatalf("modifica multipla: %+v %+v", a, b)
	}

	// Preset, off, undo.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CompressorPresets[2].Fields()})
	if !CompressorPresets[2].Matches(cue(c, ids[0]).Compressor) || cue(c, ids[0]).Compressor.Ratio != 6 {
		t.Fatalf("preset: %+v", cue(c, ids[0]).Compressor)
	}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{CompEnabled: ptr(false)}})
	if compParams(cue(c, ids[0])) != nil {
		t.Fatal("compressore spento: nessun parametro al motore")
	}
	for range 3 {
		_ = c.Execute(Undo{})
	}
	if a := cue(c, ids[0]).Compressor; a == nil || a.Ratio != 4 || a.ThresholdDB != -18 || !a.Enabled {
		t.Fatalf("annulla: %+v", a)
	}
	if cue(c, ids[1]).Compressor != nil {
		t.Fatal("annulla: la seconda cue torna senza compressore")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[0]).Compressor != nil {
		t.Fatal("annulla della creazione")
	}
	_ = c.Execute(Redo{})
	if cue(c, ids[0]).Compressor == nil {
		t.Fatal("ripeti")
	}

	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{ClearCompressor: true}})
	if cue(c, ids[0]).Compressor != nil {
		t.Fatal("togli")
	}
	if err := c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{CompRatio: ptr(30.0)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rapporto fuori range: %v", err)
	}
	if err := c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{CompAttackMS: ptr(math.NaN())}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("NaN: %v", err)
	}
}

func TestLimiterSetting(t *testing.T) {
	c, _ := newTestCore(t)
	s := c.Snapshot().Show
	if !s.Settings.Outputs.Main.Limiter || !masterLimiterActive(s) {
		t.Fatal("limiter acceso di default")
	}
	_ = c.Execute(UpdateShowSettings{Fields: ShowSettingsFields{Limiter: ptr(false)}})
	if c.Snapshot().Show.Settings.Outputs.Main.Limiter {
		t.Fatal("limiter spento")
	}
	_ = c.Execute(Undo{})
	if !c.Snapshot().Show.Settings.Outputs.Main.Limiter {
		t.Fatal("annulla")
	}
}

func TestLevelThroughCompressor(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 2)
	// The first cue has a compressor working on the tone (threshold below
	// its level): to reach −16 it needs about +9.8 dB instead of +5.8.
	comp := show.Compressor{Enabled: true, ThresholdDB: -20, Ratio: 2, AttackMS: 5, ReleaseMS: 100, KneeDB: 0}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Compressor: &comp}})

	events := c.Subscribe()
	if err := c.Execute(LevelCues{IDs: ids}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, events, EvInfo) // "analyzing … cues…"
	ev := waitEvent(t, events, EvInfo)
	if !strings.Contains(ev.Message, "livellate 2 cue") {
		t.Fatalf("messaggio: %q", ev.Message)
	}
	plain, compressed := *cue(c, ids[1]).LevelGainDB, *cue(c, ids[0]).LevelGainDB
	if plain != 5.8 {
		t.Fatalf("cue senza compressore: %v", plain)
	}
	// The compressor takes away level: more gain is needed before it.
	if compressed <= plain+1 || compressed > MaxLevelGainDB {
		t.Fatalf("cue con compressore: %v", compressed)
	}
	// The compressed signal, with that gain, is at the target.
	q := cue(c, ids[0])
	// Starting estimate = gain found: if it is right, the search stops there.
	j := loudJob{path: *q.AudioFile, proc: true, comp: compParams(q), target: -16, raw: -16 - compressed}
	g, _, _, err := levelThroughProcessing(j, nil)
	if err != nil || math.Abs(g-compressed) > 0.15 {
		t.Fatalf("la misura col guadagno trovato non è al target: %v %v", g, err)
	}
	// The processed loudness stays in the cue, tied to the processing.
	if pl := q.ProcessedLoudness; pl == nil || pl.Key != q.ProcessingKey() || math.Abs(pl.LUFS+16) > 0.2 {
		t.Fatalf("loudness elaborato: %+v", pl)
	}
	if cue(c, ids[1]).ProcessedLoudness != nil {
		t.Fatal("senza elaborazione niente loudness elaborato")
	}
	if s := c.Snapshot(); len(s.Analyzing) != 0 || s.Analysis.Total != 0 {
		t.Fatalf("analisi finite: %+v %+v", s.Analyzing, s.Analysis)
	}

	// Changing the compressor does not re-level by itself; re-leveling does.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{CompThresholdDB: ptr(-22.0)}})
	if *cue(c, ids[0]).LevelGainDB != compressed {
		t.Fatal("il guadagno resta finché non si rilivella")
	}
	_ = c.Execute(LevelCues{IDs: ids[:1]})
	eventually(t, "rilivellata", func() bool { return *cue(c, ids[0]).LevelGainDB > compressed })
	_ = c.Execute(Undo{})
	if *cue(c, ids[0]).LevelGainDB != compressed {
		t.Fatal("annulla del rilivellamento")
	}
}

func TestLiveCompressorReduction(t *testing.T) {
	c, eng := newTestCore(t)
	id := addTones(t, c, 1)[0]
	// The tone is at about −21 dBFS: with the threshold at −30 the compressor works.
	comp := show.Compressor{Enabled: true, ThresholdDB: -30, Ratio: 4, AttackMS: 1, ReleaseMS: 150}
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Compressor: &comp}})
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.3)
	live := c.Live()
	if len(live) != 1 || !live[0].Compressor || live[0].Reduction < 5 {
		t.Fatalf("riduzione in riproduzione: %+v", live)
	}
	// Turned off live: the reduction releases.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{CompEnabled: ptr(false)}})
	render(eng, 0.5) // 150 ms release
	c.Live()
	render(eng, 0.05)
	if live := c.Live(); live[0].Compressor || live[0].Reduction > 1 {
		t.Fatalf("compressore spento: %+v", live)
	}
}
