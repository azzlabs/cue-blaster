package vlc

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test runs only where libVLC is installed (usually not in CI).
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

// TestExtract extracts the audio of the videos given by CUEBLASTER_TEST_VIDEOS
// (separated by ":"), if any.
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

// With the fadeParams parameters the "adjust" filter (same integer arithmetic
// as libVLC 3) scales the luma around video black (16) without
// clipping the shadows; at 0 it is full black.
func TestFadeParams(t *testing.T) {
	for _, k := range []float64{1, 0.75, 0.5, 0.2, 0.05, 0} {
		c, b, s := fadeParams(k)
		cont := int(c * 255)
		lum := int((b - 1.0) * 255)
		lum += 128 - cont/2
		for _, y := range []int{16, 40, 128, 235} {
			got := min(max(lum+cont*y/256, 0), 255)
			want := 16 + k*float64(y-16)
			if k == 0 {
				want = 0
			}
			if math.Abs(float64(got)-want) > 2 {
				t.Fatalf("k=%v Y=%d: %d, atteso %.1f", k, y, got, want)
			}
		}
		if s != float32(k) {
			t.Fatalf("saturazione %v", s)
		}
	}
}
