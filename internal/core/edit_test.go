package core

import (
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

func ptr[T any](v T) *T { return &v }

func addTones(t *testing.T, c *Core, n int) []string {
	t.Helper()
	paths := make([]string, n)
	for i := range paths {
		paths[i] = filepath.Join(td, "tone-48k-stereo.wav")
	}
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: paths}); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, q := range firstCollection(c).Cues {
		ids = append(ids, q.ID)
	}
	return ids
}

func cue(c *Core, id string) *show.Cue {
	q, _, _ := c.Snapshot().Show.FindCue(id)
	return q
}

func names(c *Core) []string {
	out := []string{}
	for _, q := range firstCollection(c).Cues {
		out = append(out, q.Number)
	}
	return out
}

func TestUpdateCuesAndUndoRedo(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 2)

	err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VolumeDB: ptr(-6.0), FadeIn: ptr(1.5), FadeCurve: ptr("linear")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if q := cue(c, id); q.VolumeDB != -6 || q.FadeIn != 1.5 || q.FadeCurve != "linear" {
			t.Fatalf("modifica multipla: %+v", q)
		}
	}
	if !c.Snapshot().CanUndo {
		t.Fatal("la modifica si può annullare")
	}
	_ = c.Execute(Undo{})
	if q := cue(c, ids[1]); q.VolumeDB != 0 || q.FadeIn != 0 || q.FadeCurve != "equal_power" {
		t.Fatalf("annulla: %+v", q)
	}
	_ = c.Execute(Redo{})
	if q := cue(c, ids[0]); q.VolumeDB != -6 {
		t.Fatalf("ripeti: %+v", q)
	}
	// Undo also removes the added files.
	_ = c.Execute(Undo{})
	_ = c.Execute(Undo{})
	if n := len(firstCollection(c).Cues); n != 0 {
		t.Fatalf("annullata l'aggiunta restano %d cue", n)
	}
	_ = c.Execute(Redo{})
	if n := len(firstCollection(c).Cues); n != 2 {
		t.Fatalf("ripetuta l'aggiunta ci sono %d cue", n)
	}
}

func TestUpdateValidation(t *testing.T) {
	c, _ := newTestCore(t)
	id := addTones(t, c, 1)[0]
	bad := []CueFields{
		{FadeIn: ptr(-1.0)},
		{FadeCurve: ptr("boh")},
		{Color: ptr("fucsia")},
		{Name: ptr("   ")},
		{VolumeDB: ptr(40.0)},
		{Start: ptr(2.0), End: ptr(1.0)},
	}
	for _, f := range bad {
		if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: f}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: atteso ErrInvalid, ho %v", f, err)
		}
	}
	// End before the current start.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Start: ptr(0.5)}})
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{End: ptr(0.4)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fine prima dell'inizio: %v", err)
	}
	// End = 0 goes back to the end of the file.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{End: ptr(0.8)}})
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{End: ptr(0.0)}})
	if cue(c, id).End != nil {
		t.Fatal("fine 0 = fine del file (nil)")
	}
}

func TestCoalescing(t *testing.T) {
	c, _ := newTestCore(t)
	id := addTones(t, c, 1)[0]
	for _, v := range []float64{-1, -2, -3, -4} {
		_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{VolumeDB: ptr(v)}})
	}
	_ = c.Execute(Undo{})
	if v := cue(c, id).VolumeDB; v != 0 {
		t.Fatalf("una serie di regolazioni si annulla in un passo: volume %v", v)
	}
	// Different fields = different steps.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{FadeIn: ptr(1.0)}})
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{FadeOut: ptr(1.0)}})
	_ = c.Execute(Undo{})
	if q := cue(c, id); q.FadeIn != 1 || q.FadeOut == 1 {
		t.Fatalf("passi distinti: %+v", q)
	}
}

func TestRemoveMoveUndo(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 4) // numbers 1 2 3 4
	_ = c.Execute(RemoveCues{IDs: []string{ids[0], ids[2]}})
	if got := names(c); len(got) != 2 || got[0] != "2" || got[1] != "4" {
		t.Fatalf("dopo l'eliminazione: %v", got)
	}
	_ = c.Execute(Undo{})
	if got := names(c); len(got) != 4 || got[0] != "1" || got[2] != "3" {
		t.Fatalf("eliminazione annullata: %v", got)
	}
	if st := c.Snapshot().Status[ids[0]]; st != StatusPreparing && st != StatusReady {
		t.Fatalf("la cue ripristinata viene preparata: %v", st)
	}

	_ = c.Execute(MoveCues{IDs: []string{ids[1], ids[2]}, Delta: -5}) // stops at the edge
	if got := names(c); got[0] != "2" || got[1] != "3" || got[2] != "1" || got[3] != "4" {
		t.Fatalf("spostamento di gruppo: %v", got)
	}
	_ = c.Execute(MoveCues{IDs: []string{ids[1], ids[2]}, Delta: 1})
	if got := names(c); got[0] != "1" || got[1] != "2" || got[2] != "3" {
		t.Fatalf("spostamento giù: %v", got)
	}
	_ = c.Execute(Undo{})
	_ = c.Execute(Undo{})
	if got := names(c); got[0] != "1" || got[1] != "2" || got[2] != "3" || got[3] != "4" {
		t.Fatalf("spostamenti annullati: %v", got)
	}
}

func TestCollectionsUndo(t *testing.T) {
	c, _ := newTestCore(t)
	addTones(t, c, 2)
	first := firstCollection(c).ID
	_ = c.Execute(AddCollection{Name: "B"})
	_ = c.Execute(RemoveCollection{ID: first})
	if cols := c.Snapshot().Show.Collections; len(cols) != 1 || cols[0].Name != "B" {
		t.Fatal("collezione eliminata")
	}
	_ = c.Execute(Undo{})
	cols := c.Snapshot().Show.Collections
	if len(cols) != 2 || cols[0].ID != first || len(cols[0].Cues) != 2 {
		t.Fatal("la collezione torna al suo posto con le sue cue")
	}
	_ = c.Execute(RenameCollection{ID: first, Name: "Nuovo"})
	_ = c.Execute(Undo{})
	if firstCollection(c).Name != "Collezione 1" {
		t.Fatal("rinomina annullata")
	}
}

func TestPasteRenumbersAndReassignsIDs(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 2)
	src := cue(c, ids[0])
	src.VolumeDB = -9
	_ = c.Execute(AddCollection{Name: "B"})
	colB := c.Snapshot().Show.Collections[1].ID

	// In the same collection: ID and number already used.
	if err := c.Execute(PasteCues{CollectionID: firstCollection(c).ID, AfterCueID: ids[0], Cues: []show.Cue{*src, *src}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	if len(cues) != 4 || cues[1].ID == ids[0] || cues[1].ID == cues[2].ID {
		t.Fatal("le cue incollate hanno ID nuovi e distinti")
	}
	if cues[1].Number != "3" || cues[2].Number != "4" || cues[1].VolumeDB != -9 {
		t.Fatalf("numeri e proprietà: %s %s %v", cues[1].Number, cues[2].Number, cues[1].VolumeDB)
	}
	// In another collection the number stays.
	_ = c.Execute(PasteCues{CollectionID: colB, Cues: []show.Cue{*src}})
	if q := c.Snapshot().Show.Collections[1].Cues[0]; q.Number != "1" {
		t.Fatalf("numero conservato: %s", q.Number)
	}
}

func TestHotEditsAndPause(t *testing.T) {
	c, eng := newTestCore(t)
	id := addTones(t, c, 1)[0]
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{FadeOut: ptr(0.0)}})
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.2)

	if err := c.Execute(PauseCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.1)
	pos := c.Live()[0].Position
	if c.Live()[0].State != engine.StatePaused {
		t.Fatal("in pausa")
	}
	render(eng, 0.1)
	if c.Live()[0].Position != pos {
		t.Fatal("in pausa la posizione non avanza")
	}
	_ = c.Execute(PauseAll{}) // all paused: resume
	render(eng, 0.1)
	if c.Live()[0].State == engine.StatePaused || c.Live()[0].Position <= pos {
		t.Fatal("ripresa")
	}

	// The end moved before the position makes the voice leave.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{End: ptr(0.1)}})
	render(eng, 0.05)
	eventually(t, "uscita per fine anticipata", func() bool { return !c.Snapshot().Active[id] })
}

func TestSetPointHereAndAudition(t *testing.T) {
	c, eng := newTestCore(t)
	id := addTones(t, c, 1)[0]
	if err := c.Execute(SetCuePointHere{ID: id}); !errors.Is(err, ErrNotPlaying) {
		t.Fatalf("I senza riproduzione: %v", err)
	}
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Start: ptr(0.2)}})
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.3)
	if fp := c.Live()[0].FilePos; math.Abs(fp-0.5) > 0.05 {
		t.Fatalf("posizione nel file con inizio a 0.2: %v", fp)
	}
	_ = c.Execute(SetCuePointHere{ID: id})
	if s := cue(c, id).Start; math.Abs(s-0.5) > 0.05 {
		t.Fatalf("I: inizio a %v", s)
	}
	render(eng, 0.2)
	if err := c.Execute(SetCuePointHere{ID: id, End: true}); err != nil { // end here = the voice leaves
		t.Fatal(err)
	}
	if e := cue(c, id).End; e == nil || *e <= cue(c, id).Start {
		t.Fatalf("O: fine %v", e)
	}
	render(eng, 2.5)
	eventually(t, "uscita dopo O", func() bool { return !c.Snapshot().Active[id] })

	// Listen to the end: starts at end−5 s (here from the start, the cue is short).
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Start: ptr(0.0), End: ptr(0.0)}})
	if err := c.Execute(AuditionCue{ID: id, End: true}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.1)
	if live := c.Live(); len(live) != 1 || live[0].FilePos > 0.2 {
		t.Fatalf("ascolto della fine: %+v", live)
	}
}

func TestWaveformComputed(t *testing.T) {
	c, _ := newTestCore(t)
	id := addTones(t, c, 1)[0]
	eventually(t, "forma d'onda", func() bool {
		q := cue(c, id)
		return q.Analysis != nil && q.Analysis.Waveform != ""
	})
	if c.Snapshot().Dirty && len(c.hist.undo) != 1 {
		t.Fatal("la forma d'onda non è una modifica annullabile")
	}
	time.Sleep(10 * time.Millisecond)
}
