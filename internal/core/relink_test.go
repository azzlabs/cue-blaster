package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelinkMissing(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	tone := filepath.Join(td, "tone-48k-stereo.wav")
	orig := filepath.Join(dir, "vecchio", "atto1", "Tono.wav")
	other := filepath.Join(dir, "vecchio", "altro.wav")
	copyFile(t, tone, orig)
	copyFile(t, tone, other)
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{orig, other}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	id, otherID := cues[0].ID, cues[1].ID
	eventually(t, "analisi", func() bool { return cue(c, id).LoudnessMeasured() })

	// Lo show "cambia computer": i file spariscono e riappaiono altrove.
	if err := os.RemoveAll(filepath.Join(dir, "vecchio")); err != nil {
		t.Fatal(err)
	}
	if got := c.MissingFiles(); len(got) != 2 {
		t.Fatalf("mancanti: %v", got)
	}
	newDir := filepath.Join(dir, "nuovo")
	want := filepath.Join(newDir, "musica", "atto1", "tono.wav") // maiuscole diverse
	copyFile(t, tone, filepath.Join(newDir, "musica", "atto0", "Tono.wav"))
	copyFile(t, tone, want)
	copyFile(t, tone, filepath.Join(newDir, ".nascosta", "altro.wav"))

	events := c.Subscribe()
	if err := c.Execute(RelinkMissing{Folder: newDir}); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, events, EvWarning)
	if !strings.Contains(ev.Message, "ricollegati 1 file, 1 ancora mancanti") {
		t.Fatalf("messaggio: %q", ev.Message)
	}
	q := cue(c, id)
	if *q.AudioFile != want {
		t.Fatalf("ricollegata a %s", *q.AudioFile)
	}
	if !q.LoudnessMeasured() {
		t.Fatal("stesso file: l'analisi resta")
	}
	eventually(t, "clip pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if got := c.MissingFiles(); len(got) != 1 || got[0] != otherID {
		t.Fatalf("ancora mancanti: %v", got)
	}

	_ = c.Execute(Undo{})
	if *cue(c, id).AudioFile != orig {
		t.Fatal("annulla")
	}
	_ = c.Execute(Redo{})
	if *cue(c, id).AudioFile != want {
		t.Fatal("ripeti")
	}

	// Nessun file trovato.
	if err := c.Execute(RelinkMissing{Folder: filepath.Join(newDir, "musica")}); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, events, EvWarning); !strings.Contains(ev.Message, "nessuno dei 1 file") {
		t.Fatalf("messaggio: %q", ev.Message)
	}
	if err := c.Execute(RelinkMissing{Folder: want}); err == nil {
		t.Fatal("non è una cartella")
	}
}

func TestBestMatch(t *testing.T) {
	got := bestMatch(`C:\Show\audio\atto2\x.wav`, []string{"/m/atto1/x.wav", "/m/Atto2/X.wav", "/a/x.wav"})
	if got != "/m/Atto2/X.wav" {
		t.Fatal(got)
	}
	if baseName(`C:\a\b.wav`) != "b.wav" || baseName("b.wav") != "b.wav" {
		t.Fatal("baseName")
	}
}
