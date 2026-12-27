package core

import (
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// Un file danneggiato (qui un'intestazione WAV che faceva andare in panic il
// decoder) segna la cue in errore e la cue non parte; quando il file cambia
// il segno sparisce e la cue riparte.
func TestDamagedFileIsFlagged(t *testing.T) {
	c, eng := newTestCore(t)
	good, err := os.ReadFile(filepath.Join(td, "tone-48k-stereo.wav"))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	r := rand.New(rand.NewSource(55)) // vedi decode.TestCorruptHeaderIsAnError
	for range 6 {
		bad[r.Intn(200)] = byte(r.Intn(256))
	}
	path := filepath.Join(t.TempDir(), "rovinato.wav")
	if err := os.WriteFile(path, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{path}}); err != nil {
		t.Fatal(err)
	}
	id := firstCollection(c).Cues[0].ID
	eventually(t, "cue in errore", func() bool { return c.Snapshot().Status[id] == StatusError })

	err = c.Execute(ToggleCue{ID: id})
	if !errors.Is(err, ErrDamaged) || !errors.Is(err, decode.ErrCorrupt) {
		t.Fatalf("avvio di un file danneggiato: %v", err)
	}
	if len(c.Live()) != 0 {
		t.Fatal("la cue danneggiata non deve partire")
	}

	// File sostituito (dimensione o data diverse): si riprova.
	if err := os.WriteFile(path, good, 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatalf("file sostituito: %v", err)
	}
	render(eng, 0.05)
	if len(c.Live()) != 1 {
		t.Fatal("con il file sano la cue parte")
	}
}

// withTimeout: risultato in tempo, oppure abbandono con il risultato tardivo
// consegnato a late una sola volta.
func TestWithTimeout(t *testing.T) {
	v, err, ok := withTimeout(time.Second, func() (int, error) { return 7, nil }, nil)
	if !ok || err != nil || v != 7 {
		t.Fatalf("in tempo: %v %v %v", v, err, ok)
	}
	got := make(chan int, 2)
	release := make(chan struct{})
	_, err, ok = withTimeout(20*time.Millisecond, func() (int, error) { <-release; return 9, nil },
		func(v int, _ error) { got <- v })
	if ok || !errors.Is(err, errSlowFile) {
		t.Fatalf("scaduto: %v %v", err, ok)
	}
	close(release)
	select {
	case v := <-got:
		if v != 9 {
			t.Fatalf("risultato tardivo %d", v)
		}
	case <-time.After(time.Second):
		t.Fatal("late non chiamata")
	}
	select {
	case <-got:
		t.Fatal("late chiamata due volte")
	case <-time.After(50 * time.Millisecond):
	}
}
