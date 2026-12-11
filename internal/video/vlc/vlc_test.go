package vlc

import (
	"errors"
	"testing"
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
