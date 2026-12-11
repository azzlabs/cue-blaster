package video

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
)

// fakeR registra le chiamate.
type fakeR struct {
	log    []string
	bright float32
	file   string
}

func (f *fakeR) Load(p string, image bool) error { f.file = p; f.log = append(f.log, "load "+p); return nil }
func (f *fakeR) Play() error                     { f.log = append(f.log, "play"); return nil }
func (f *fakeR) Stop()                           { f.file = ""; f.log = append(f.log, "stop") }
func (f *fakeR) SetPause(on bool)                { f.log = append(f.log, fmt.Sprint("pause ", on)) }
func (f *fakeR) SetBrightness(b float32)         { f.bright = b }
func (f *fakeR) SetFit(fit string, w, h int)     { f.log = append(f.log, fmt.Sprintf("fit %s %dx%d", fit, w, h)) }
func (f *fakeR) Marquee(t string, size int)      { f.log = append(f.log, "marquee "+t) }
func (f *fakeR) Release()                        {}

func setup() (*Manager, *fakeR, *[]core.VisualState) {
	vis := &[]core.VisualState{}
	r := &fakeR{}
	m := NewManager(func() []core.VisualState { return *vis }, func(uintptr) (Renderer, error) { return r, nil })
	m.Attach("out", 1, 1920, 1080)
	return m, r, vis
}

func TestShowFollowsEnvelope(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	m.Tick(t0)
	if len(r.log) != 0 {
		t.Fatalf("niente in onda: %v", r.log)
	}
	*vis = []core.VisualState{{CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Fit: "cover", Envelope: 0.25, Seq: 1}}
	m.Tick(t0)
	if r.file != "a.png" || r.bright != 0.25 || !strings.Contains(strings.Join(r.log, ";"), "fit cover 1920x1080") {
		t.Fatalf("avvio: %v %v", r.log, r.bright)
	}
	if m.OnAir()["out"] != "a" {
		t.Fatal("in onda")
	}
	(*vis)[0].Envelope = 1
	m.Tick(t0.Add(time.Second))
	if r.bright != 1 {
		t.Fatalf("luminosità: %v", r.bright)
	}
	// Pausa e ripresa.
	(*vis)[0].Paused = true
	m.Tick(t0.Add(time.Second))
	(*vis)[0].Paused = false
	m.Tick(t0.Add(time.Second))
	if !strings.Contains(strings.Join(r.log, ";"), "pause true;pause false") {
		t.Fatalf("pausa: %v", r.log)
	}
	// Fermata di colpo: la finestra torna allo sfondo.
	*vis = nil
	m.Tick(t0.Add(2 * time.Second))
	if r.file != "" || len(m.OnAir()) != 0 {
		t.Fatalf("stop: %v", r.log)
	}
}

func TestSwitchThroughBlack(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	*vis = []core.VisualState{{CueID: "a", OutputID: "out", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	// Parte b con fade-in di 2 s: a va al nero in 1 s, poi b sale in 1 s.
	*vis = []core.VisualState{
		{CueID: "a", OutputID: "out", File: "a.png", Envelope: 0.9, Stopping: true, Seq: 1},
		{CueID: "b", OutputID: "out", File: "b.png", Envelope: 0.1, FadeIn: 2, Seq: 2},
	}
	m.Tick(t0)
	m.Tick(t0.Add(500 * time.Millisecond))
	if r.file != "a.png" || r.bright < 0.3 || r.bright > 0.5 {
		t.Fatalf("a metà dell'uscita: %v %v", r.file, r.bright)
	}
	m.Tick(t0.Add(time.Second))
	if r.file != "b.png" || r.bright != 0 {
		t.Fatalf("cambio al nero: %v %v", r.file, r.bright)
	}
	(*vis)[1].Envelope = 0.75
	m.Tick(t0.Add(1500 * time.Millisecond))
	if r.bright < 0.45 || r.bright > 0.55 {
		t.Fatalf("salita di b: %v", r.bright)
	}
	m.Tick(t0.Add(2100 * time.Millisecond))
	if r.bright != 0.75 {
		t.Fatalf("finita la salita conta l'inviluppo: %v", r.bright)
	}
	// Una cue che si sta fermando non torna in onda.
	*vis = []core.VisualState{{CueID: "a", OutputID: "out", File: "a.png", Envelope: 0.5, Stopping: true, Seq: 1}}
	m.Tick(t0.Add(3 * time.Second))
	if r.file != "" {
		t.Fatalf("niente in onda: %v", r.file)
	}
}

func TestCutWithoutFadeIn(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	*vis = []core.VisualState{{CueID: "a", OutputID: "out", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	*vis = []core.VisualState{{CueID: "b", OutputID: "out", File: "b.png", Envelope: 1, Seq: 2}}
	m.Tick(t0)
	if r.file != "b.png" || r.bright != 1 {
		t.Fatalf("cambio secco: %v %v", r.file, r.bright)
	}
	// Visivi di altre finestre e finestre non collegate non interferiscono.
	*vis = append(*vis, core.VisualState{CueID: "c", OutputID: "altra", File: "c.png", Seq: 3})
	m.Tick(t0)
	if r.file != "b.png" {
		t.Fatal("altra finestra")
	}
	m.Identify("out", "Uscita 1")
	m.Tick(t0.Add(4 * time.Second))
	if !strings.Contains(strings.Join(r.log, ";"), "marquee Uscita 1") || !strings.HasSuffix(strings.Join(r.log, ";"), "marquee ") {
		t.Fatalf("identifica: %v", r.log)
	}
}
