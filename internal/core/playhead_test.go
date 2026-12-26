package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

func playheadOf(c *Core) string {
	s := c.Snapshot()
	return s.Playheads[s.Show.Collections[0].ID]
}

func TestGoAdvancesAndRestarts(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addTones(t, c, 3)
	col := firstCollection(c).ID
	if playheadOf(c) != ids[0] {
		t.Fatal("playhead iniziale sulla prima cue")
	}
	if err := c.Execute(Go{CollectionID: col}); err != nil {
		t.Fatal(err)
	}
	if !c.Snapshot().Active[ids[0]] || playheadOf(c) != ids[1] {
		t.Fatal("GO avvia la cue e sposta il playhead")
	}
	render(eng, 0.3)

	// GO su una cue già attiva la riavvia da capo.
	_ = c.Execute(SetPlayhead{CollectionID: col, CueID: ids[0]})
	_ = c.Execute(Go{CollectionID: col})
	render(eng, 0.05)
	live := c.Live()
	if len(live) != 1 || live[0].CueID != ids[0] || live[0].Position > 0.2 {
		t.Fatalf("riavvio: %+v", live)
	}
	if n := len(eng.Voices()); n != 2 {
		t.Fatalf("durante il riavvio la voce vecchia sfuma: %d voci", n)
	}

	// A fine lista il playhead si ferma.
	_ = c.Execute(MovePlayhead{CollectionID: col, Delta: 10})
	if playheadOf(c) != "" {
		t.Fatal("playhead dopo l'ultima")
	}
	if err := c.Execute(Go{CollectionID: col}); !errors.Is(err, ErrEndOfList) {
		t.Fatalf("GO a fine lista: %v", err)
	}
}

func TestGoOnMissingFileStillAdvances(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "a.wav")
	copyFile(t, filepath.Join(td, "tone-48k-stereo.wav"), f)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{f, filepath.Join(td, "tone-48k-mono.wav")}})
	ids := []string{firstCollection(c).Cues[0].ID, firstCollection(c).Cues[1].ID}
	waitReady(t, c, ids...)
	removeFile(t, f)
	if err := c.Execute(Go{CollectionID: firstCollection(c).ID}); err == nil {
		t.Fatal("la cue senza file non parte")
	}
	if playheadOf(c) != ids[1] {
		t.Fatal("il playhead avanza comunque")
	}
}

func TestPlayheadFollowsEdits(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 3)
	col := firstCollection(c).ID
	_ = c.Execute(SetPlayhead{CollectionID: col, CueID: ids[1]})
	_ = c.Execute(RemoveCues{IDs: []string{ids[1]}})
	if playheadOf(c) != ids[2] {
		t.Fatal("cue eliminata: il playhead passa alla successiva")
	}
	_ = c.Execute(MoveCue{ID: ids[2], Delta: -1})
	if playheadOf(c) != ids[2] {
		t.Fatal("il playhead segue la cue spostata")
	}
	_ = c.Execute(MovePlayhead{CollectionID: col, Delta: 5})
	more := addTones(t, c, 1)
	if playheadOf(c) != more[len(more)-1] {
		t.Fatal("playhead a fine lista: raggiunge la cue aggiunta in fondo")
	}
}

// chain prepara tre cue da 1 s: la prima concatenata alla seconda.
func chain(t *testing.T, c *Core, overlap float64) []string {
	ids := addTones(t, c, 3)
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{FadeOut: ptr(0.0)}})
	after := show.FollowAfter
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Follow: &after, FollowOverlap: &overlap}})
	return ids
}

func TestFollowAfterNaturalEnd(t *testing.T) {
	c, eng := newTestCore(t)
	ids := chain(t, c, 0)
	_ = c.Execute(Go{CollectionID: firstCollection(c).ID}) // playhead → 2
	render(eng, 1.1)
	eventually(t, "parte la successiva", func() bool { return c.Snapshot().Active[ids[1]] })
	if c.Snapshot().Active[ids[2]] {
		t.Fatal("la seconda non è concatenata")
	}
	if playheadOf(c) != ids[2] {
		t.Fatal("il playhead segue la catena")
	}
}

func TestFollowOverlapStartsBeforeEnd(t *testing.T) {
	c, eng := newTestCore(t)
	ids := chain(t, c, 0.5)
	_ = c.Execute(ToggleCue{ID: ids[0]}) // avvio diretto: il playhead non si muove
	render(eng, 0.6)
	eventually(t, "sovrapposizione", func() bool {
		s := c.Snapshot()
		return s.Active[ids[0]] && s.Active[ids[1]]
	})
	if playheadOf(c) != ids[0] {
		t.Fatal("con avvio diretto il playhead resta dov'era")
	}
}

func TestStopCancelsFollow(t *testing.T) {
	c, eng := newTestCore(t)
	ids := chain(t, c, 0)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.3)
	_ = c.Execute(StopCue{ID: ids[0]})
	render(eng, 1.0)
	eventually(t, "fine", func() bool { return !c.Snapshot().Active[ids[0]] })
	render(eng, 0.1)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("lo stop manuale annulla la concatenazione")
	}

	// In loop non c'è fine naturale: la successiva parte solo togliendo il loop.
	on := true
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Loop: &on}})
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 1.5)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("in loop non si concatena")
	}
	off := false
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Loop: &off}})
	render(eng, 1.1)
	eventually(t, "loop tolto: parte la successiva", func() bool { return c.Snapshot().Active[ids[1]] })
}

func TestSceneModeBlocksEdits(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 2)
	_ = c.Execute(SetSceneMode{On: true})
	for _, cmd := range []Command{
		RemoveCues{IDs: ids}, UpdateCues{IDs: ids, Fields: CueFields{VolumeDB: ptr(-3.0)}},
		AddCollection{Name: "x"}, Undo{}, OpenShow{Path: "x"}, NewShow{},
	} {
		if err := c.Execute(cmd); !errors.Is(err, ErrLocked) {
			t.Fatalf("%T in scena: %v", cmd, err)
		}
	}
	if err := c.Execute(Go{CollectionID: firstCollection(c).ID}); err != nil {
		t.Fatalf("GO in scena: %v", err)
	}
	_ = c.Execute(SetSceneMode{On: false})
	if err := c.Execute(RemoveCues{IDs: ids[1:]}); err != nil {
		t.Fatal(err)
	}
}

func TestAutosaveAndRecovery(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "show.cueshow")
	audio := filepath.Join(dir, "a.wav")
	copyFile(t, filepath.Join(td, "tone-48k-stereo.wav"), audio)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{audio}})
	if err := c.Execute(SaveShow{Path: path}); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.RecoveryFile(path); ok {
		t.Fatal("appena salvato non c'è recupero")
	}

	_ = c.Execute(UpdateCues{IDs: []string{firstCollection(c).Cues[0].ID}, Fields: CueFields{Name: ptr("Modificata")}})
	if err := c.Autosave(); err != nil {
		t.Fatal(err)
	}
	auto, ok := c.RecoveryFile(path)
	if !ok || auto != path+AutosaveSuffix {
		t.Fatal("dopo le modifiche c'è il recupero")
	}

	// Un altro nucleo (l'app riaperta dopo un crash) lo recupera.
	c2, _ := newTestCore(t)
	if err := c2.Execute(OpenShow{Path: path, Recover: true}); err != nil {
		t.Fatal(err)
	}
	s := c2.Snapshot()
	q := s.Show.Collections[0].Cues[0]
	if q.Name != "Modificata" || !s.Dirty || s.Path != path || *q.AudioFile != audio {
		t.Fatalf("recupero: %q dirty=%v path=%q file=%q", q.Name, s.Dirty, s.Path, *q.AudioFile)
	}
	if err := c2.Execute(SaveShow{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + AutosaveSuffix); !os.IsNotExist(err) {
		t.Fatal("salvando il recupero sparisce")
	}

	// Riaprire senza recuperare lo scarta.
	_ = c.Execute(UpdateCues{IDs: []string{firstCollection(c).Cues[0].ID}, Fields: CueFields{Name: ptr("Ancora")}})
	_ = c.Autosave()
	_ = c2.Execute(OpenShow{Path: path})
	if _, err := os.Stat(path + AutosaveSuffix); !os.IsNotExist(err) {
		t.Fatal("recupero rifiutato: il file sparisce")
	}
}

// withChain: ids[0] parte insieme a ids[1] dopo delay secondi.
func withChain(t *testing.T, c *Core, delay float64) []string {
	ids := addTones(t, c, 3)
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{FadeOut: ptr(0.0)}})
	with := show.FollowWith
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Follow: &with, FollowDelay: &delay}})
	return ids
}

func TestFollowWithStartsTogether(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 0)
	if !cue(c, ids[0]).StopOnOtherStart || !cue(c, ids[1]).StopOnOtherStart {
		t.Fatal("le cue nuove si fermano quando ne parte un'altra")
	}
	_ = c.Execute(Go{CollectionID: firstCollection(c).ID})
	s := c.Snapshot()
	if !s.Active[ids[0]] || !s.Active[ids[1]] || s.Active[ids[2]] {
		t.Fatalf("GO su una cue with: parte anche la successiva (attive %v)", s.Active)
	}
	if playheadOf(c) != ids[2] {
		t.Fatal("il playhead va dopo la catena")
	}
	render(eng, 0.2)
	s = c.Snapshot()
	if !s.Active[ids[0]] || !s.Active[ids[1]] {
		t.Fatal("le cue dello stesso lancio non si fermano tra loro")
	}

	// Un lancio separato ferma le cue che lo prevedono.
	_ = c.Execute(ToggleCue{ID: ids[2]})
	render(eng, 0.1)
	eventually(t, "lancio separato", func() bool {
		s := c.Snapshot()
		return !s.Active[ids[0]] && !s.Active[ids[1]] && s.Active[ids[2]]
	})
}

func TestFollowWithDelay(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 0.3)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.15)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("prima del ritardo la successiva non parte")
	}
	render(eng, 0.25)
	eventually(t, "dopo il ritardo", func() bool { return c.Snapshot().Active[ids[1]] })
	if !c.Snapshot().Active[ids[0]] {
		t.Fatal("la cue with continua")
	}
	if playheadOf(c) != ids[0] {
		t.Fatal("con avvio diretto il playhead resta dov'era")
	}
	_ = c.Execute(StopAll{})
	render(eng, 1.5)
	eventually(t, "tutto fermo", func() bool { return len(c.Snapshot().Active) == 0 })

	// Uno stop prima del ritardo annulla la successiva.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	_ = c.Execute(StopCue{ID: ids[0]})
	render(eng, 0.6)
	eventually(t, "stop", func() bool { return !c.Snapshot().Active[ids[0]] })
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("lo stop prima del ritardo annulla la successiva")
	}

	// La pausa sospende il ritardo.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	_ = c.Execute(PauseCue{ID: ids[0]})
	render(eng, 0.5)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("in pausa il ritardo non scorre")
	}
	_ = c.Execute(PauseCue{ID: ids[0]})
	render(eng, 0.3)
	eventually(t, "ripresa", func() bool { return c.Snapshot().Active[ids[1]] })
}

func TestFollowWithDelayLongerThanCue(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 30)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 1.2)
	eventually(t, "parte alla fine", func() bool { return c.Snapshot().Active[ids[1]] })
}

func TestMixedChain(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 0)
	after := show.FollowAfter
	_ = c.Execute(UpdateCues{IDs: ids[1:2], Fields: CueFields{Follow: &after}})
	_ = c.Execute(Go{CollectionID: firstCollection(c).ID})
	if playheadOf(c) != ids[2] {
		t.Fatal("dopo il GO il playhead è sulla cue after")
	}
	render(eng, 1.2)
	eventually(t, "la terza parte dopo la seconda", func() bool { return c.Snapshot().Active[ids[2]] })
	if playheadOf(c) != "" {
		t.Fatal("il playhead segue tutta la catena")
	}
}
