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
	// A band on a cue without EQ creates it on and flat.
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{EQBand: &band, EQBandDB: &db}}); err != nil {
		t.Fatal(err)
	}
	q := cue(c, ids[0])
	if q.EQ == nil || !q.EQ.Enabled || q.EQ.GainsDB[5] != 4 || q.EQ.GainsDB[4] != 0 || !q.EQ.Active() {
		t.Fatalf("EQ: %+v", q.EQ)
	}
	// Different bands on several cues stay different.
	band2, db2 := 0, -6.0
	_ = c.Execute(UpdateCues{IDs: ids[1:], Fields: CueFields{EQBand: &band2, EQBandDB: &db2}})
	if g := cue(c, ids[1]).EQ.GainsDB; g[0] != -6 || g[5] != 4 {
		t.Fatalf("second cue: %v", g)
	}
	// Invalid values.
	big, bad := 13.0, 10
	for _, f := range []CueFields{{EQBand: &band, EQBandDB: &big}, {EQBand: &bad, EQBandDB: &db}, {EQBand: &band}} {
		if err := c.Execute(UpdateCues{IDs: ids, Fields: f}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid accepted: %+v", f)
		}
	}
	// Paste the whole EQ on both, then undo.
	paste := show.EQ{Enabled: true, GainsDB: [10]float64{1, 2, 3}}
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{EQ: &paste}})
	if *cue(c, ids[0]).EQ != paste || *cue(c, ids[1]).EQ != paste {
		t.Fatal("paste")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[1]).EQ.GainsDB[0] != -6 {
		t.Fatal("undo of the paste")
	}
	// Live: changing the EQ of a playing cue does not block anything.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	off := false
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQEnabled: &off}})
	render(eng, 0.1)
	if cue(c, ids[0]).EQ.Active() {
		t.Fatal("off")
	}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{ClearEQ: true}})
	if cue(c, ids[0]).EQ != nil {
		t.Fatal("removed")
	}
}

func TestShowPresets(t *testing.T) {
	c, _ := newTestCore(t)
	comp := show.Compressor{ThresholdDB: -15, Ratio: 4, AttackMS: 5, ReleaseMS: 200, KneeDB: 3, MakeupDB: 2}
	if err := c.Execute(SaveCompressorPreset{Name: " Voice ", Compressor: comp}); err != nil {
		t.Fatal(err)
	}
	comp.Ratio = 6
	_ = c.Execute(SaveCompressorPreset{Name: "voice", Compressor: comp}) // same name: replaces
	ps := c.Snapshot().Show.Settings.CompPresets
	if len(ps) != 1 || ps[0].Name != "voice" || ps[0].Compressor.Ratio != 6 || !ps[0].Compressor.Enabled {
		t.Fatalf("preset: %+v", ps)
	}
	_ = c.Execute(SaveEQPreset{Name: "Small room", EQ: show.EQ{GainsDB: [10]float64{-3}}})
	if eq := c.Snapshot().Show.Settings.EQPresets; len(eq) != 1 || !eq[0].EQ.Enabled {
		t.Fatalf("preset EQ: %+v", eq)
	}
	if err := c.Execute(SaveEQPreset{Name: " "}); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty name")
	}
	_ = c.Execute(RemovePreset{Name: "Small room", EQ: true})
	if len(c.Snapshot().Show.Settings.EQPresets) != 0 {
		t.Fatal("deleted")
	}
	_ = c.Execute(Undo{})
	if len(c.Snapshot().Show.Settings.EQPresets) != 1 {
		t.Fatal("undo of the deletion")
	}
	if !c.Snapshot().Dirty {
		t.Fatal("presets are show edits")
	}
	_ = c.Execute(SetSceneMode{On: true})
	if err := c.Execute(SaveCompressorPreset{Name: "x", Compressor: comp}); !errors.Is(err, ErrLocked) {
		t.Fatal("locked in show mode")
	}
}

func TestLevelThroughEQ(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 2)
	// +6 dB on all bands: the tone comes out more than 6 dB louder (neighboring
	// bands add up), so more than 6 dB less gain is needed.
	eq := show.EQ{Enabled: true}
	for i := range eq.GainsDB {
		eq.GainsDB[i] = 6
	}
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQ: &eq}})
	events := c.Subscribe()
	_ = c.Execute(LevelCues{IDs: ids})
	waitEvent(t, events, EvInfo)
	ev := waitEvent(t, events, EvInfo)
	if !strings.Contains(ev.Message, "2 cue(s) leveled") {
		t.Fatalf("message: %q", ev.Message)
	}
	plain, eqd := *cue(c, ids[1]).LevelGainDB, *cue(c, ids[0]).LevelGainDB
	if d := plain - eqd; d < 6 || d > 11 {
		t.Fatalf("gain with EQ %v, without %v", eqd, plain)
	}
	q := cue(c, ids[0])
	if pl := q.ProcessedLoudness; pl == nil || math.Abs(pl.LUFS+16) > 0.2 || pl.Key != q.ProcessingKey() {
		t.Fatalf("processed loudness: %+v", pl)
	}
	// Changing the EQ the key no longer matches.
	band, db := 0, 0.0
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{EQBand: &band, EQBandDB: &db}})
	if q := cue(c, ids[0]); q.ProcessedLoudness.Key == q.ProcessingKey() {
		t.Fatal("stale key after the edit")
	}
}
