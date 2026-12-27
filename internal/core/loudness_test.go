package core

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

// tone-48k-stereo.wav: −21.76 LUFS, true peak −21.07 dBTP (see internal/loudness).

func waitEvent(t *testing.T, ch <-chan Event, kind EventKind) Event {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Kind == kind {
				return ev
			}
		case <-timeout:
			t.Fatalf("evento %d non arrivato", kind)
		}
	}
}

func TestAutoAnalysisOnAdd(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 2)
	eventually(t, "misure pronte", func() bool {
		s := c.Snapshot()
		return len(s.Analyzing) == 0 && measured(cue(c, ids[0])) && measured(cue(c, ids[1]))
	})
	a := cue(c, ids[0]).Analysis
	if math.Abs(*a.IntegratedLUFS+21.76) > 0.05 || math.Abs(*a.TruePeakDBTP+21.07) > 0.1 {
		t.Fatalf("misura: %v LUFS, %v dBTP", *a.IntegratedLUFS, *a.TruePeakDBTP)
	}
	if s := c.Snapshot(); s.Dirty != true || s.Analysis.Total != 0 {
		t.Fatalf("avanzamento azzerato a fine coda: %+v", s.Analysis)
	}

	// Changing the start makes the measurement stale, and automatic analysis redoes it.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Start: ptr(0.5)}})
	if measured(cue(c, ids[0])) {
		t.Fatal("misura vecchia dopo il taglio")
	}
	eventually(t, "rimisurata", func() bool { return measured(cue(c, ids[0])) })
	if r := cue(c, ids[0]).Analysis.MeasuredRange; r[0] != 0.5 || r[1] != 0 {
		t.Fatalf("intervallo misurato: %v", r)
	}
}

func TestAutoAnalysisOff(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 1)
	time.Sleep(200 * time.Millisecond)
	if s := c.Snapshot(); len(s.Analyzing) != 0 || measured(cue(c, ids[0])) {
		t.Fatal("analisi automatica disattivata")
	}
	_ = c.Execute(AnalyzeLoudness{IDs: ids})
	eventually(t, "analisi manuale", func() bool { return measured(cue(c, ids[0])) })
}

func TestLevelWaitsForAnalysisAndUndoes(t *testing.T) {
	c, _ := newTestCore(t)
	c.SetAutoAnalyze(false)
	ids := addTones(t, c, 2)
	events := c.Subscribe()
	if err := c.Execute(LevelCues{IDs: ids}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, events, EvInfo) // "analyzing 2 cues…"
	ev := waitEvent(t, events, EvInfo)
	if !strings.Contains(ev.Message, "livellate 2 cue") {
		t.Fatalf("messaggio: %q", ev.Message)
	}
	for _, id := range ids {
		if g := cue(c, id).LevelGainDB; g == nil || *g != 5.8 {
			t.Fatalf("guadagno: %v", g)
		}
	}
	if g := cue(c, ids[0]).GainDB(); g != 5.8 {
		t.Fatalf("guadagno effettivo: %v", g)
	}
	// A single undo step, and the cue goes back to "not leveled".
	_ = c.Execute(Undo{})
	for _, id := range ids {
		if cue(c, id).LevelGainDB != nil {
			t.Fatal("annulla toglie il livellamento")
		}
	}
	_ = c.Execute(Redo{})
	if cue(c, ids[1]).LevelGainDB == nil {
		t.Fatal("ripeti")
	}

	// High target: the gain stops at +12 dB and is reported.
	_ = c.Execute(UpdateShowSettings{Fields: ShowSettingsFields{LoudnessTargetLUFS: ptr(-8.0)}})
	_ = c.Execute(LevelCues{IDs: ids[:1]}) // measurements already ready: immediately
	if g := *cue(c, ids[0]).LevelGainDB; g != MaxLevelGainDB {
		t.Fatalf("massimo: %v", g)
	}
	if ev := waitEvent(t, events, EvInfo); !strings.Contains(ev.Message, "1 limitate") {
		t.Fatalf("messaggio: %q", ev.Message)
	}

	// Clear.
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{ClearLevelGain: true}})
	if cue(c, ids[0]).LevelGainDB != nil || cue(c, ids[1]).LevelGainDB != nil {
		t.Fatal("azzera")
	}
}

func TestLevelGain(t *testing.T) {
	cases := []struct {
		target, lufs, tp float64
		limit            bool
		want             float64
		limited          bool
	}{
		{-16, -20, -10, true, 4, false},
		{-16, -10, -0.5, true, -6, false}, // it goes down: no limit
		{-16, -22, -3, true, 2, true},     // the peak stops at −1 dBTP
		{-16, -22, -3, false, 6, false},   // with compressor or limiter: full
		{-16, -40, -30, true, 12, true},   // maximum +12 dB
		{-16, -16.04, -5, true, 0, false},
	}
	for _, x := range cases {
		g, lim := LevelGain(x.target, x.lufs, x.tp, x.limit)
		if g != x.want || lim != x.limited {
			t.Errorf("%+v: %v %v", x, g, lim)
		}
	}
}

func TestShowSettings(t *testing.T) {
	c, _ := newTestCore(t)
	if err := c.Execute(UpdateShowSettings{Fields: ShowSettingsFields{LoudnessTargetLUFS: ptr(-40.0)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("target fuori range: %v", err)
	}
	_ = c.Execute(UpdateShowSettings{Fields: ShowSettingsFields{LoudnessTargetLUFS: ptr(-23.0), DefaultFadeOut: ptr(1.0)}})
	if s := c.Snapshot().Show.Settings; s.LoudnessTargetLUFS != -23 || s.DefaultFadeOut != 1 || s.PanicFade != 1 {
		t.Fatalf("impostazioni: %+v", s)
	}
	_ = c.Execute(Undo{})
	if s := c.Snapshot().Show.Settings; s.LoudnessTargetLUFS != -16 || s.DefaultFadeOut != 2 {
		t.Fatalf("annulla: %+v", s)
	}
	_ = c.Execute(SetSceneMode{On: true})
	if err := c.Execute(LevelCues{}); !errors.Is(err, ErrLocked) {
		t.Fatal("livellare in scena")
	}
	_ = c.Execute(SetSceneMode{On: false})
	_ = c.Execute(NewShow{Name: "x", FirstCollection: "y", LoudnessTargetLUFS: -14})
	if c.Snapshot().Show.Settings.LoudnessTargetLUFS != -14 {
		t.Fatal("target del nuovo show")
	}
}
