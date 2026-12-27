package mediacache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakeExtractor(data int, hasAudio bool) Extractor {
	return func(src, dst string, progress func(float64)) (float64, bool, error) {
		if !hasAudio {
			return 8, false, nil
		}
		progress(0.5)
		return 20, true, os.WriteFile(dst, make([]byte, data), 0o644)
	}
}

func TestFillLookup(t *testing.T) {
	dir := t.TempDir()
	c, err := Open(filepath.Join(dir, "cache"), 0)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "a.mp4")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Lookup(src); ok {
		t.Fatal("empty cache: found")
	}
	var prog float64
	e, err := c.Fill(src, fakeExtractor(1000, true), func(p float64) { prog = p })
	if err != nil || !e.HasAudio || e.Duration != 20 || prog != 0.5 {
		t.Fatalf("Fill: %+v %v %v", e, err, prog)
	}
	got, ok := c.Lookup(src)
	if !ok || got.Audio != e.Audio || got.Duration != 20 {
		t.Fatalf("Lookup: %+v %v", got, ok)
	}
	// The file changes: the entry is no longer valid.
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(src, later, later)
	if _, ok := c.Lookup(src); ok {
		t.Fatal("file changed: found")
	}
	// Video without audio.
	mute := filepath.Join(dir, "m.mp4")
	_ = os.WriteFile(mute, []byte("m"), 0o644)
	e, err = c.Fill(mute, fakeExtractor(0, false), nil)
	if err != nil || e.HasAudio || e.Audio != "" {
		t.Fatalf("silent: %+v %v", e, err)
	}
	if got, ok := c.Lookup(mute); !ok || got.HasAudio || got.Duration != 8 {
		t.Fatalf("silent Lookup: %+v %v", got, ok)
	}
	// Error: no entry.
	bad := filepath.Join(dir, "b.mp4")
	_ = os.WriteFile(bad, []byte("b"), 0o644)
	_, err = c.Fill(bad, func(src, dst string, p func(float64)) (float64, bool, error) {
		_ = os.WriteFile(dst, []byte("x"), 0o644)
		return 0, false, errors.New("broken")
	}, nil)
	if err == nil {
		t.Fatal("error lost")
	}
	if _, ok := c.Lookup(bad); ok {
		t.Fatal("entry after an error")
	}
	if err := c.Clear(); err != nil || c.Size() != 0 {
		t.Fatalf("Clear: %v, %d bytes", err, c.Size())
	}
}

func TestTrimLRU(t *testing.T) {
	dir := t.TempDir()
	c, _ := Open(filepath.Join(dir, "cache"), 2500)
	var srcs []string
	for i, name := range []string{"1.mp4", "2.mp4", "3.mp4"} {
		src := filepath.Join(dir, name)
		_ = os.WriteFile(src, []byte(name), 0o644)
		srcs = append(srcs, src)
		if _, err := c.Fill(src, fakeExtractor(1000, true), func(float64) {}); err != nil {
			t.Fatal(err)
		}
		// Distinct use dates (the oldest is the first).
		key, _ := Key(src)
		old := time.Now().Add(time.Duration(i-10) * time.Minute)
		_ = os.Chtimes(c.AudioPath(key), old, old)
		_ = os.Chtimes(c.metaPath(key), old, old)
	}
	// Three ~1 KB entries with a 2.5 KB limit: at the third the first is gone.
	if _, ok := c.Lookup(srcs[0]); ok {
		t.Fatal("the oldest one is still there")
	}
	if _, ok := c.Lookup(srcs[2]); !ok {
		t.Fatal("the last one was deleted")
	}
	c.SetLimit(1500)
	if _, ok := c.Lookup(srcs[1]); ok {
		t.Fatal("after SetLimit the least recent remains")
	}
	if _, ok := c.Lookup(srcs[2]); !ok {
		t.Fatal("after SetLimit the most recent was deleted")
	}
}
