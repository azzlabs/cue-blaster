package vlc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Il test gira solo dove libVLC è installata (in CI di solito no).
func TestLoad(t *testing.T) {
	l, err := Load()
	if errors.Is(err, ErrNotFound) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if l.Version == "" || l.Path == "" {
		t.Fatalf("versione/percorso: %+v", l)
	}
	p, err := l.NewPlayer()
	if err != nil {
		t.Fatal(err)
	}
	if p.State() != StateNothing || p.Time() != -1 {
		t.Fatalf("player nuovo: %v %v", p.State(), p.Time())
	}
	p.SetFit("cover", 1920, 1080)
	p.SetBrightness(0.5)
	p.Release()
	t.Logf("libVLC %s da %s", l.Version, l.Path)
}

// TestExtract estrae l'audio dei video indicati da CUEBLASTER_TEST_VIDEOS
// (separati da ":"), se ci sono.
func TestExtract(t *testing.T) {
	list := os.Getenv("CUEBLASTER_TEST_VIDEOS")
	if list == "" {
		t.Skip("CUEBLASTER_TEST_VIDEOS non impostata")
	}
	l, err := Load()
	if err != nil {
		t.Skip(err)
	}
	for _, src := range strings.Split(list, ":") {
		dst := filepath.Join(t.TempDir(), "out.wav")
		t0 := time.Now()
		var last float64
		in, err := l.ExtractAudio(context.Background(), src, dst, func(p float64) { last = p })
		fi, _ := os.Stat(dst)
		var size int64
		if fi != nil {
			size = fi.Size()
		}
		t.Logf("%s: %+v err=%v in %v, progress %.2f, wav %d byte", filepath.Base(src), in, err, time.Since(t0), last, size)
	}
}
