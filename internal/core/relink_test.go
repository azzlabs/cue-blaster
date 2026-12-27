package core

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRelinkMissing(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	tone := filepath.Join(td, "tone-48k-stereo.wav")
	orig := filepath.Join(dir, "old", "act1", "Tone.wav")
	other := filepath.Join(dir, "old", "other.wav")
	copyFile(t, tone, orig)
	copyFile(t, tone, other)
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{orig, other}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	id, otherID := cues[0].ID, cues[1].ID
	eventually(t, "analysis", func() bool { return cue(c, id).LoudnessMeasured() })
	waitReady(t, c, id, otherID)

	// The show "changes computer": the files disappear and reappear elsewhere.
	removeAll(t, filepath.Join(dir, "old"))
	if got := c.MissingFiles(); len(got) != 2 {
		t.Fatalf("missing: %v", got)
	}
	newDir := filepath.Join(dir, "new")
	want := filepath.Join(newDir, "music", "act1", "tone.wav") // different case
	copyFile(t, tone, filepath.Join(newDir, "music", "act0", "Tone.wav"))
	copyFile(t, tone, want)
	copyFile(t, tone, filepath.Join(newDir, ".hidden", "other.wav"))

	events := c.Subscribe()
	if err := c.Execute(RelinkMissing{Folder: newDir}); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, events, EvWarning)
	if !strings.Contains(ev.Message, "1 file(s) relinked, 1 still missing") {
		t.Fatalf("message: %q", ev.Message)
	}
	q := cue(c, id)
	if *q.AudioFile != want {
		t.Fatalf("relinked to %s", *q.AudioFile)
	}
	if !q.LoudnessMeasured() {
		t.Fatal("same file: the analysis stays")
	}
	eventually(t, "clip ready", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if got := c.MissingFiles(); len(got) != 1 || got[0] != otherID {
		t.Fatalf("still missing: %v", got)
	}

	_ = c.Execute(Undo{})
	if *cue(c, id).AudioFile != orig {
		t.Fatal("undo")
	}
	_ = c.Execute(Redo{})
	if *cue(c, id).AudioFile != want {
		t.Fatal("redo")
	}

	// No file found.
	if err := c.Execute(RelinkMissing{Folder: filepath.Join(newDir, "music")}); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, events, EvWarning); !strings.Contains(ev.Message, "none of the 1 missing files") {
		t.Fatalf("message: %q", ev.Message)
	}
	if err := c.Execute(RelinkMissing{Folder: want}); err == nil {
		t.Fatal("not a folder")
	}
}

func TestBestMatch(t *testing.T) {
	got := bestMatch(`C:\Show\audio\act2\x.wav`, []string{"/m/act1/x.wav", "/m/Act2/X.wav", "/a/x.wav"})
	if got != "/m/Act2/X.wav" {
		t.Fatal(got)
	}
	if baseName(`C:\a\b.wav`) != "b.wav" || baseName("b.wav") != "b.wav" {
		t.Fatal("baseName")
	}
}
