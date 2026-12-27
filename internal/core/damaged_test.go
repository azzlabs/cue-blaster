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

// A damaged file (here a WAV header that made the decoder panic)
// marks the cue in error and the cue does not start; when the file changes
// the mark disappears and the cue starts again.
func TestDamagedFileIsFlagged(t *testing.T) {
	c, eng := newTestCore(t)
	good, err := os.ReadFile(filepath.Join(td, "tone-48k-stereo.wav"))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	r := rand.New(rand.NewSource(55)) // see decode.TestCorruptHeaderIsAnError
	for range 6 {
		bad[r.Intn(200)] = byte(r.Intn(256))
	}
	path := filepath.Join(t.TempDir(), "corrupted.wav")
	if err := os.WriteFile(path, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{path}}); err != nil {
		t.Fatal(err)
	}
	id := firstCollection(c).Cues[0].ID
	eventually(t, "cue in error", func() bool { return c.Snapshot().Status[id] == StatusError })

	err = c.Execute(ToggleCue{ID: id})
	if !errors.Is(err, ErrDamaged) || !errors.Is(err, decode.ErrCorrupt) {
		t.Fatalf("start of a damaged file: %v", err)
	}
	if len(c.Live()) != 0 {
		t.Fatal("the damaged cue must not start")
	}

	// File replaced (different size or date): try again.
	if err := os.WriteFile(path, good, 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatalf("file replaced: %v", err)
	}
	render(eng, 0.05)
	if len(c.Live()) != 1 {
		t.Fatal("with the healthy file the cue starts")
	}
}

// withTimeout: result in time, or abandonment with the late result
// delivered to late only once.
func TestWithTimeout(t *testing.T) {
	v, err, ok := withTimeout(time.Second, func() (int, error) { return 7, nil }, nil)
	if !ok || err != nil || v != 7 {
		t.Fatalf("in time: %v %v %v", v, err, ok)
	}
	got := make(chan int, 2)
	release := make(chan struct{})
	_, err, ok = withTimeout(20*time.Millisecond, func() (int, error) { <-release; return 9, nil },
		func(v int, _ error) { got <- v })
	if ok || !errors.Is(err, errSlowFile) {
		t.Fatalf("expired: %v %v", err, ok)
	}
	close(release)
	select {
	case v := <-got:
		if v != 9 {
			t.Fatalf("late result %d", v)
		}
	case <-time.After(time.Second):
		t.Fatal("late not called")
	}
	select {
	case <-got:
		t.Fatal("late called twice")
	case <-time.After(50 * time.Millisecond):
	}
}
