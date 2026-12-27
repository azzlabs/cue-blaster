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
		t.Fatal("initial playhead on the first cue")
	}
	if err := c.Execute(Go{CollectionID: col}); err != nil {
		t.Fatal(err)
	}
	if !c.Snapshot().Active[ids[0]] || playheadOf(c) != ids[1] {
		t.Fatal("GO starts the cue and moves the playhead")
	}
	render(eng, 0.3)

	// GO on an already active cue restarts it from the top.
	_ = c.Execute(SetPlayhead{CollectionID: col, CueID: ids[0]})
	_ = c.Execute(Go{CollectionID: col})
	render(eng, 0.05)
	live := c.Live()
	if len(live) != 1 || live[0].CueID != ids[0] || live[0].Position > 0.2 {
		t.Fatalf("restart: %+v", live)
	}
	if n := len(eng.Voices()); n != 2 {
		t.Fatalf("during the restart the old voice fades out: %d voices", n)
	}

	// At the end of the list the playhead stops.
	_ = c.Execute(MovePlayhead{CollectionID: col, Delta: 10})
	if playheadOf(c) != "" {
		t.Fatal("playhead after the last")
	}
	if err := c.Execute(Go{CollectionID: col}); !errors.Is(err, ErrEndOfList) {
		t.Fatalf("GO at the end of the list: %v", err)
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
		t.Fatal("the cue without a file does not start")
	}
	if playheadOf(c) != ids[1] {
		t.Fatal("the playhead advances anyway")
	}
}

func TestPlayheadFollowsEdits(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 3)
	col := firstCollection(c).ID
	_ = c.Execute(SetPlayhead{CollectionID: col, CueID: ids[1]})
	_ = c.Execute(RemoveCues{IDs: []string{ids[1]}})
	if playheadOf(c) != ids[2] {
		t.Fatal("cue deleted: the playhead moves to the next one")
	}
	_ = c.Execute(MoveCue{ID: ids[2], Delta: -1})
	if playheadOf(c) != ids[2] {
		t.Fatal("the playhead follows the moved cue")
	}
	_ = c.Execute(MovePlayhead{CollectionID: col, Delta: 5})
	more := addTones(t, c, 1)
	if playheadOf(c) != more[len(more)-1] {
		t.Fatal("playhead at the end of the list: it reaches the cue added at the end")
	}
}

// chain prepares three 1 s cues: the first chained to the second.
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
	eventually(t, "the next one starts", func() bool { return c.Snapshot().Active[ids[1]] })
	if c.Snapshot().Active[ids[2]] {
		t.Fatal("the second one is not chained")
	}
	if playheadOf(c) != ids[2] {
		t.Fatal("the playhead follows the chain")
	}
}

func TestFollowOverlapStartsBeforeEnd(t *testing.T) {
	c, eng := newTestCore(t)
	ids := chain(t, c, 0.5)
	_ = c.Execute(ToggleCue{ID: ids[0]}) // direct start: the playhead does not move
	render(eng, 0.6)
	eventually(t, "overlap", func() bool {
		s := c.Snapshot()
		return s.Active[ids[0]] && s.Active[ids[1]]
	})
	if playheadOf(c) != ids[0] {
		t.Fatal("with a direct start the playhead stays where it was")
	}
}

func TestStopCancelsFollow(t *testing.T) {
	c, eng := newTestCore(t)
	ids := chain(t, c, 0)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.3)
	_ = c.Execute(StopCue{ID: ids[0]})
	render(eng, 1.0)
	eventually(t, "end", func() bool { return !c.Snapshot().Active[ids[0]] })
	render(eng, 0.1)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("the manual stop cancels chaining")
	}

	// In loop there is no natural end: the next one starts only when the loop is removed.
	on := true
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Loop: &on}})
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 1.5)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("no chaining while looping")
	}
	off := false
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Loop: &off}})
	render(eng, 1.1)
	eventually(t, "loop removed: the next one starts", func() bool { return c.Snapshot().Active[ids[1]] })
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
		t.Fatal("right after saving there is no recovery")
	}

	_ = c.Execute(UpdateCues{IDs: []string{firstCollection(c).Cues[0].ID}, Fields: CueFields{Name: ptr("Edited")}})
	if err := c.Autosave(); err != nil {
		t.Fatal(err)
	}
	auto, ok := c.RecoveryFile(path)
	if !ok || auto != path+AutosaveSuffix {
		t.Fatal("after edits there is a recovery")
	}

	// Another core (the app reopened after a crash) recovers it.
	c2, _ := newTestCore(t)
	if err := c2.Execute(OpenShow{Path: path, Recover: true}); err != nil {
		t.Fatal(err)
	}
	s := c2.Snapshot()
	q := s.Show.Collections[0].Cues[0]
	if q.Name != "Edited" || !s.Dirty || s.Path != path || *q.AudioFile != audio {
		t.Fatalf("recovery: %q dirty=%v path=%q file=%q", q.Name, s.Dirty, s.Path, *q.AudioFile)
	}
	if err := c2.Execute(SaveShow{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + AutosaveSuffix); !os.IsNotExist(err) {
		t.Fatal("saving makes the recovery disappear")
	}

	// Reopening without recovering discards it.
	_ = c.Execute(UpdateCues{IDs: []string{firstCollection(c).Cues[0].ID}, Fields: CueFields{Name: ptr("Ancora")}})
	_ = c.Autosave()
	_ = c2.Execute(OpenShow{Path: path})
	if _, err := os.Stat(path + AutosaveSuffix); !os.IsNotExist(err) {
		t.Fatal("recovery declined: the file disappears")
	}
}

// withChain: ids[0] starts together with ids[1] after delay seconds.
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
		t.Fatal("new cues stop when another one starts")
	}
	_ = c.Execute(Go{CollectionID: firstCollection(c).ID})
	s := c.Snapshot()
	if !s.Active[ids[0]] || !s.Active[ids[1]] || s.Active[ids[2]] {
		t.Fatalf("GO on a with cue: the next one starts too (active %v)", s.Active)
	}
	if playheadOf(c) != ids[2] {
		t.Fatal("the playhead goes after the chain")
	}
	render(eng, 0.2)
	s = c.Snapshot()
	if !s.Active[ids[0]] || !s.Active[ids[1]] {
		t.Fatal("cues of the same launch do not stop each other")
	}

	// A separate launch stops the cues that ask for it.
	_ = c.Execute(ToggleCue{ID: ids[2]})
	render(eng, 0.1)
	eventually(t, "separate launch", func() bool {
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
		t.Fatal("before the delay the next one does not start")
	}
	render(eng, 0.25)
	eventually(t, "after the delay", func() bool { return c.Snapshot().Active[ids[1]] })
	if !c.Snapshot().Active[ids[0]] {
		t.Fatal("the with cue continues")
	}
	if playheadOf(c) != ids[0] {
		t.Fatal("with a direct start the playhead stays where it was")
	}
	_ = c.Execute(StopAll{})
	render(eng, 1.5)
	eventually(t, "everything stopped", func() bool { return len(c.Snapshot().Active) == 0 })

	// A stop before the delay cancels the next one.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	_ = c.Execute(StopCue{ID: ids[0]})
	render(eng, 0.6)
	eventually(t, "stop", func() bool { return !c.Snapshot().Active[ids[0]] })
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("a stop before the delay cancels the next one")
	}

	// Pause suspends the delay.
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 0.1)
	_ = c.Execute(PauseCue{ID: ids[0]})
	render(eng, 0.5)
	if c.Snapshot().Active[ids[1]] {
		t.Fatal("while paused the delay does not run")
	}
	_ = c.Execute(PauseCue{ID: ids[0]})
	render(eng, 0.3)
	eventually(t, "resumed", func() bool { return c.Snapshot().Active[ids[1]] })
}

func TestFollowWithDelayLongerThanCue(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 30)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	render(eng, 1.2)
	eventually(t, "starts at the end", func() bool { return c.Snapshot().Active[ids[1]] })
}

func TestMixedChain(t *testing.T) {
	c, eng := newTestCore(t)
	ids := withChain(t, c, 0)
	after := show.FollowAfter
	_ = c.Execute(UpdateCues{IDs: ids[1:2], Fields: CueFields{Follow: &after}})
	_ = c.Execute(Go{CollectionID: firstCollection(c).ID})
	if playheadOf(c) != ids[2] {
		t.Fatal("after GO the playhead is on the after cue")
	}
	render(eng, 1.2)
	eventually(t, "the third starts after the second", func() bool { return c.Snapshot().Active[ids[2]] })
	if playheadOf(c) != "" {
		t.Fatal("the playhead follows the whole chain")
	}
}
