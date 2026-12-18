package video

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// fakeR registra le chiamate. La posizione del video la decide il test
// (time); playing dice se il video è partito.
type fakeR struct {
	log     []string
	bright  float32
	file    string
	start   float64
	time    int64
	rate    float32
	playing bool
	loop    bool
	view    *fakeView
}

func (f *fakeR) Load(p string, image bool, start float64, loop bool) error {
	f.file, f.start, f.loop = p, start, loop
	f.log = append(f.log, "load "+p)
	return nil
}
func (f *fakeR) Play() error             { f.log = append(f.log, "play"); return nil }
func (f *fakeR) Stop()                   { f.file = ""; f.log = append(f.log, "stop") }
func (f *fakeR) SetPause(on bool)        { f.log = append(f.log, fmt.Sprint("pause ", on)) }
func (f *fakeR) Time() int64             { return f.time }
func (f *fakeR) SetTime(ms int64)        { f.time = ms; f.log = append(f.log, fmt.Sprint("seek ", ms)) }
func (f *fakeR) SetRate(r float32)       { f.rate = r; f.log = append(f.log, fmt.Sprint("rate ", r)) }
func (f *fakeR) Playing() bool           { return f.playing }
func (f *fakeR) SetBrightness(b float32) { f.bright = b }
func (f *fakeR) SetFit(fit string, w, h int) {
	f.log = append(f.log, fmt.Sprintf("fit %s %dx%d", fit, w, h))
}
func (f *fakeR) Marquee(t string, size int) { f.log = append(f.log, "marquee "+t) }
func (f *fakeR) Release()                   {}

// fakeView registra posizione e visibilità della vista.
type fakeView struct {
	rect     [4]float64
	visible  bool
	sets     int
	fades    bool    // sa fare la dissolvenza da sé (come su macOS)
	opacity  float64 // ultima opacità impostata
	second   bool    // ha la seconda vista (dissolvenza incrociata)
	opacity2 float64
}

func (v *fakeView) Handle() uintptr { return 1 }
func (v *fakeView) SetRect(x, y, w, h float64) {
	v.rect = [4]float64{x, y, w, h}
	v.sets++
}
func (v *fakeView) SetVisible(on bool)   { v.visible = on }
func (v *fakeView) Fades() bool          { return v.fades }
func (v *fakeView) SetOpacity(a float64) { v.opacity = a }
func (v *fakeView) Handle2() uintptr {
	if v.second {
		return 2
	}
	return 0
}
func (v *fakeView) SetOpacity2(a float64) { v.opacity2 = a }

func setup() (*Manager, *fakeR, *[]core.VisualState) {
	m, r, vis, _ := setupNext()
	return m, r, vis
}

func setupNext() (*Manager, *fakeR, *[]core.VisualState, *[]core.VisualState) {
	vis, next := &[]core.VisualState{}, &[]core.VisualState{}
	r := &fakeR{rate: 1, time: -1, view: &fakeView{}}
	m := NewManager(func() ([]core.VisualState, []core.VisualState) { return *vis, *next },
		func(uintptr) (Renderer, error) { return r, nil })
	m.Attach("out", r.view, 1920, 1080)
	return m, r, vis, next
}

func TestShowFollowsEnvelope(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	m.Tick(t0)
	if len(r.log) != 0 {
		t.Fatalf("niente in onda: %v", r.log)
	}
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Fit: "cover", Envelope: 0.25, Seq: 1}}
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
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	// Parte b con fade-in di 2 s: a va al nero in 1 s, poi b sale in 1 s.
	*vis = []core.VisualState{
		{Brightness: 1, CueID: "a", OutputID: "out", File: "a.png", Envelope: 0.9, Stopping: true, Seq: 1},
		{Brightness: 1, CueID: "b", OutputID: "out", File: "b.png", Envelope: 0.1, FadeIn: 2, Seq: 2},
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
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", File: "a.png", Envelope: 0.5, Stopping: true, Seq: 1}}
	m.Tick(t0.Add(3 * time.Second))
	if r.file != "" {
		t.Fatalf("niente in onda: %v", r.file)
	}
}

func TestCutWithoutFadeIn(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	*vis = []core.VisualState{{Brightness: 1, CueID: "b", OutputID: "out", File: "b.png", Envelope: 1, Seq: 2}}
	m.Tick(t0)
	if r.file != "b.png" || r.bright != 1 {
		t.Fatalf("cambio secco: %v %v", r.file, r.bright)
	}
	// Visivi di altre finestre e finestre non collegate non interferiscono.
	*vis = append(*vis, core.VisualState{Brightness: 1, CueID: "c", OutputID: "altra", File: "c.png", Seq: 3})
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

func TestPreloadNextVideo(t *testing.T) {
	m, r, vis, next := setupNext()
	t0 := time.Now()
	*next = []core.VisualState{{Brightness: 1, CueID: "v", OutputID: "out", Kind: "video", File: "v.mp4", FilePos: 2, Fit: "contain"}}
	m.Tick(t0)
	if r.file != "v.mp4" || r.start != 2 || r.bright != 0 || len(m.OnAir()) != 0 {
		t.Fatalf("pre-caricato al nero: %v %v %v", r.log, r.start, r.bright)
	}
	m.Tick(t0)
	r.playing = true
	m.Tick(t0)
	if !strings.HasSuffix(strings.Join(r.log, ";"), "pause true;seek 2000") {
		t.Fatalf("in pausa sul punto di inizio: %v", r.log)
	}
	// GO: basta sbloccarlo, senza ricaricare.
	n := len(r.log)
	*next = nil
	*vis = []core.VisualState{{Brightness: 1, CueID: "v", OutputID: "out", Kind: "video", File: "v.mp4", FilePos: 2, Envelope: 1, Seq: 1}}
	m.Tick(t0)
	if got := strings.Join(r.log[n:], ";"); strings.Contains(got, "load") || !strings.Contains(got, "pause false") ||
		r.bright != 1 || m.OnAir()["out"] != "v" {
		t.Fatalf("sblocco: %v", got)
	}

	// Con uno sfondo non si pre-carica; cambiando la prossima cue si toglie.
	*vis = nil
	m.Tick(t0)
	m.SetBackground("out", true)
	*next = []core.VisualState{{Brightness: 1, CueID: "w", OutputID: "out", Kind: "video", File: "w.mp4"}}
	m.Tick(t0)
	if r.file != "" {
		t.Fatalf("sfondo: %v", r.log)
	}
	m.SetBackground("out", false)
	m.Tick(t0)
	*next = nil
	m.Tick(t0)
	if r.file != "" {
		t.Fatalf("prossima tolta: %v", r.log)
	}
}

func TestVideoSync(t *testing.T) {
	m, r, vis := setup()
	m.SetLatency(0.1)
	t0 := time.Now()
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	v := core.VisualState{Brightness: 1, CueID: "v", OutputID: "out", Kind: "video", File: "v.mp4", FilePos: 0, Envelope: 1, Seq: 1}
	*vis = []core.VisualState{v}
	m.Tick(t0)
	if r.start != 0 {
		t.Fatalf("all'inizio senza salto: %v", r.start)
	}
	// Il video parte 300 ms in ritardo: al primo controllo si salta.
	tick := func(d time.Duration, audio float64, video int64) {
		(*vis)[0].FilePos = audio
		r.time = video
		m.Tick(at(d))
	}
	tick(0, 0, 0)
	tick(600*time.Millisecond, 0.6, 200) // primo aggiornamento: 200 ms, audio a 500 ms (latenza)
	if !strings.Contains(strings.Join(r.log, ";"), "seek 550") {
		t.Fatalf("salto: %v", r.log)
	}
	// Dopo il salto: 80 ms indietro → velocità +2 %.
	tick(1300*time.Millisecond, 1.3, 1100)
	tick(1400*time.Millisecond, 1.4, 1120)
	if r.rate != 1.02 {
		t.Fatalf("correzione morbida: %v (%v)", r.rate, r.log)
	}
	// Rientrato: velocità normale.
	tick(2000*time.Millisecond, 2.0, 1895)
	if r.rate != 1 {
		t.Fatalf("rientro: %v (%v)", r.rate, r.log)
	}
	// Scarto piccolo: niente.
	n := len(r.log)
	tick(2600*time.Millisecond, 2.6, 2525)
	if len(r.log) != n {
		t.Fatalf("scarto tollerato: %v", r.log[n:])
	}
}

func TestCollectionBackdrop(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	m.SetBackdrops([]core.Backdrop{{OutputID: "out", File: "loop.mp4", Kind: "video", Fit: "cover"}})
	m.Tick(t0)
	if r.file != "loop.mp4" || !r.loop || r.start != 0 || len(m.OnAir()) != 0 {
		t.Fatalf("sfondo: %q loop=%v %v", r.file, r.loop, m.OnAir())
	}
	m.Tick(t0.Add(2 * time.Second))
	if r.bright != 1 {
		t.Fatalf("luminosità dello sfondo: %v", r.bright)
	}
	// Parte una cue: lo sfondo scende al nero (metà del fade-in), poi la cue.
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Envelope: 0, FadeIn: 2, Seq: 1}}
	m.Tick(t0.Add(2 * time.Second))
	if r.file != "loop.mp4" {
		t.Fatal("lo sfondo deve prima andare al nero")
	}
	m.Tick(t0.Add(3*time.Second + time.Millisecond))
	if r.file != "a.png" || r.loop || m.OnAir()["out"] != "a" {
		t.Fatalf("cue sopra lo sfondo: %q %v", r.file, m.OnAir())
	}
	// Finita la cue torna lo sfondo; tolto lo sfondo, la finestra si svuota.
	*vis = nil
	m.Tick(t0.Add(5 * time.Second))
	if r.file != "loop.mp4" || len(m.OnAir()) != 0 {
		t.Fatalf("ritorno allo sfondo: %q", r.file)
	}
	m.SetBackdrops(nil)
	m.Tick(t0.Add(6 * time.Second))
	if r.file != "" {
		t.Fatalf("senza sfondo: %q", r.file)
	}
}

// Un video che resta indietro (decoder lento) non viene fatto saltare a ogni
// controllo: dopo un salto si aspetta, correggendo con la velocità.
func TestSeekBackoff(t *testing.T) {
	m, r, vis := setup()
	m.SetLatency(0.1)
	t0 := time.Now()
	*vis = []core.VisualState{{Brightness: 1, CueID: "v", OutputID: "out", Kind: "video", File: "v.mp4", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	tick := func(d time.Duration, audio float64, video int64) {
		(*vis)[0].FilePos = audio
		r.time = video
		m.Tick(t0.Add(d))
	}
	seeks := func() int { return strings.Count(strings.Join(r.log, ";"), "seek ") }
	tick(0, 0, 0)
	tick(600*time.Millisecond, 0.6, 200) // 300 ms indietro: salto
	if seeks() != 1 {
		t.Fatalf("primo salto: %v", r.log)
	}
	tick(1300*time.Millisecond, 1.3, 800) // ancora 400 ms indietro: niente salto, velocità
	if seeks() != 1 || r.rate != 1.02 {
		t.Fatalf("attesa dopo il salto: %v", r.log)
	}
	tick(2700*time.Millisecond, 2.7, 1900) // attesa finita: si risalta
	if seeks() != 2 {
		t.Fatalf("secondo salto: %v", r.log)
	}
	tick(3400*time.Millisecond, 3.4, 2600) // 700 ms: ora l'attesa è di 4 s
	tick(4000*time.Millisecond, 4.0, 3000)
	if seeks() != 2 {
		t.Fatalf("attesa raddoppiata: %v", r.log)
	}
}

// OnAir non aspetta il gestore (Tick può tenerlo durante chiamate lente a
// libVLC).
func TestOnAirWithoutLock(t *testing.T) {
	m, _, vis := setup()
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(time.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.OnAir()["out"] != "a" {
		t.Fatalf("in onda: %v", m.OnAir())
	}
}

// Inquadratura e luminosità della cue: la vista segue le modifiche dal vivo,
// la luminosità limita l'inviluppo, la vista si nasconde senza visivo.
func TestFramingAndBrightness(t *testing.T) {
	m, r, vis := setup()
	if r.view.rect != [4]float64{0, 0, 1, 1} || r.view.visible {
		t.Fatalf("all'inizio: %+v", r.view)
	}
	t0 := time.Now()
	*vis = []core.VisualState{{Brightness: 0.5, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Envelope: 1, Seq: 1,
		Framing: show.Framing{X: 0.1, Zoom: 0.5}}}
	m.Tick(t0)
	if r.view.rect != [4]float64{0.35, 0.25, 0.5, 0.5} || !r.view.visible || r.bright != 0.5 {
		t.Fatalf("in onda: %+v bright=%v", r.view, r.bright)
	}
	// Fade-out: l'inviluppo lavora sotto la luminosità.
	(*vis)[0].Envelope = 0.5
	m.Tick(t0.Add(time.Second / 60))
	if r.bright != 0.25 {
		t.Fatalf("metà fade: %v", r.bright)
	}
	// Modifica dal vivo; la stessa inquadratura non si riapplica.
	(*vis)[0].Framing.Zoom = 2
	m.Tick(t0.Add(2 * time.Second / 60))
	n := r.view.sets
	m.Tick(t0.Add(3 * time.Second / 60))
	if r.view.rect != [4]float64{-0.4, -0.5, 2, 2} || r.view.sets != n {
		t.Fatalf("dal vivo: %+v", r.view)
	}
	// Ridimensionando si riapplica (la vista nativa dipende dalla finestra).
	m.Resize("out", 1280, 720)
	if r.view.sets != n+1 {
		t.Fatalf("ridimensionamento: %+v", r.view)
	}
	*vis = nil
	m.Tick(t0.Add(4 * time.Second / 60))
	if r.view.visible {
		t.Fatal("senza visivo la vista si nasconde")
	}
}

// Dove la vista sa fare la dissolvenza (macOS) la luminosità passa dalla sua
// opacità e il filtro del renderer non si usa.
func TestFadeWithViewOpacity(t *testing.T) {
	m, r, vis := setup()
	r.view.fades, r.bright = true, -1
	t0 := time.Now()
	*vis = []core.VisualState{{Brightness: 0.8, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Envelope: 0.5, Seq: 1}}
	m.Tick(t0)
	if math.Abs(r.view.opacity-0.4) > 1e-9 || r.bright != -1 {
		t.Fatalf("opacità %v, filtro %v", r.view.opacity, r.bright)
	}
	(*vis)[0].Envelope = 1
	m.Tick(t0.Add(time.Second / 60))
	if math.Abs(r.view.opacity-0.8) > 1e-9 || r.bright != -1 {
		t.Fatalf("opacità %v, filtro %v", r.view.opacity, r.bright)
	}
}

// Uno specchio mostra quello che va sull'originale (cambio via nero e
// pre-caricamento compresi), con il suo renderer; in onda su tutte e due.
func TestMirrorOutput(t *testing.T) {
	m, r, vis, next := setupNext()
	r2 := &fakeR{rate: 1, time: -1, view: &fakeView{}}
	m.newR = func(uintptr) (Renderer, error) { return r2, nil }
	m.Attach("specchio", r2.view, 1280, 720)
	m.SetMirrors(map[string]string{"specchio": "out"})
	*next = []core.VisualState{{Brightness: 1, CueID: "v", OutputID: "out", Kind: "video", File: "v.mp4", FilePos: 2}}
	m.Tick(time.Now())
	if r.file != "v.mp4" || r2.file != "v.mp4" || r2.start != 2 {
		t.Fatalf("pre-caricamento: %q %q", r.file, r2.file)
	}
	*next = nil
	*vis = []core.VisualState{{Brightness: 1, CueID: "a", OutputID: "out", Kind: "image", File: "a.png", Envelope: 1, Seq: 1}}
	m.Tick(time.Now())
	if r.file != "a.png" || r2.file != "a.png" || r2.bright != 1 || !r2.view.visible {
		t.Fatalf("in onda: %q %q %v", r.file, r2.file, r2.bright)
	}
	if air := m.OnAir(); air["out"] != "a" || air["specchio"] != "a" {
		t.Fatalf("in onda: %v", air)
	}
	*vis = nil
	m.Tick(time.Now())
	if r2.file != "" || r2.view.visible {
		t.Fatalf("fine: %q", r2.file)
	}
}

// Slideshow (M11f-1): il cambio d'immagine passa dal nero a metà della
// dissolvenza, con un solo player.
func TestSlideshowThroughBlack(t *testing.T) {
	m, r, vis := setup()
	t0 := time.Now()
	st := core.VisualState{Brightness: 0.8, CueID: "s", OutputID: "out", Kind: show.VisualSlideshow,
		File: "a.png", NextFile: "b.png", Envelope: 1, Seq: 1}
	*vis = []core.VisualState{st}
	m.Tick(t0)
	if r.file != "a.png" || math.Abs(float64(r.bright)-0.8) > 1e-6 {
		t.Fatalf("prima: %v %v", r.file, r.bright)
	}
	(*vis)[0].Cross = 0.25 // a metà della discesa
	m.Tick(t0.Add(100 * time.Millisecond))
	if r.file != "a.png" || math.Abs(float64(r.bright)-0.4) > 1e-6 {
		t.Fatalf("discesa: %v %v", r.file, r.bright)
	}
	(*vis)[0].Cross = 0.75 // a metà della salita, già sulla successiva
	m.Tick(t0.Add(200 * time.Millisecond))
	if r.file != "b.png" || math.Abs(float64(r.bright)-0.4) > 1e-6 || m.OnAir()["out"] != "s" {
		t.Fatalf("salita: %v %v", r.file, r.bright)
	}
	// Dissolvenza finita: il nucleo dice che la corrente è b.
	(*vis)[0].File, (*vis)[0].NextFile, (*vis)[0].Cross = "b.png", "c.png", 0
	n := len(r.log)
	m.Tick(t0.Add(300 * time.Millisecond))
	if r.file != "b.png" || math.Abs(float64(r.bright)-0.8) > 1e-6 {
		t.Fatalf("piena: %v %v", r.file, r.bright)
	}
	if strings.Contains(strings.Join(r.log[n:], ";"), "load") {
		t.Fatalf("niente ricaricamenti: %v", r.log[n:])
	}
}

// setupTwo è come setup, con una vista che sa fare la dissolvenza e ha la
// seconda vista: il gestore crea due player (r per la prima, r2 per la
// seconda).
func setupTwo() (*Manager, *fakeR, *fakeR, *fakeView, *[]core.VisualState) {
	vis := &[]core.VisualState{}
	view := &fakeView{fades: true, second: true}
	r, r2 := &fakeR{rate: 1, time: -1, view: view}, &fakeR{rate: 1, time: -1, view: view}
	m := NewManager(func() ([]core.VisualState, []core.VisualState) { return *vis, nil },
		func(h uintptr) (Renderer, error) {
			if h == 2 {
				return r2, nil
			}
			return r, nil
		})
	m.Attach("out", view, 1920, 1080)
	return m, r, r2, view, vis
}

// Slideshow (M11f-2): l'immagine successiva si pre-carica nel secondo
// player e la dissolvenza incrociata divide la luminosità tra le due viste,
// in modo esatto sul nero.
func TestSlideshowCrossfade(t *testing.T) {
	m, r, r2, view, vis := setupTwo()
	t0 := time.Now()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	*vis = []core.VisualState{{Brightness: 1, CueID: "s", OutputID: "out", Kind: show.VisualSlideshow,
		File: "a.png", NextFile: "b.png", Envelope: 1, Seq: 1}}
	m.Tick(t0)
	m.Tick(t0.Add(10 * time.Millisecond))
	if r.file != "a.png" || r2.file != "b.png" || !near(view.opacity, 1) || !near(view.opacity2, 0) {
		t.Fatalf("corrente e successiva pre-caricata: %q %q %v %v", r.file, r2.file, view.opacity, view.opacity2)
	}
	// A metà della dissolvenza, con la cue al 50 %: ognuna vale 0,25 sul nero.
	(*vis)[0].Cross, (*vis)[0].Envelope = 0.5, 0.5
	m.Tick(t0.Add(100 * time.Millisecond))
	a0, a1 := view.opacity, view.opacity2
	if !near(a1, 0.25) || !near(a0*(1-a1), 0.25) {
		t.Fatalf("metà dissolvenza: %v %v", a0, a1)
	}
	// Dissolvenza finita: b (nel secondo player) è la corrente, c si
	// pre-carica nel primo, che sta sotto ed è trasparente.
	(*vis)[0].File, (*vis)[0].NextFile, (*vis)[0].Cross, (*vis)[0].Envelope = "b.png", "c.png", 0, 1
	n := len(r2.log)
	m.Tick(t0.Add(200 * time.Millisecond))
	if r2.file != "b.png" || r.file != "c.png" || !near(view.opacity2, 1) {
		t.Fatalf("scambio: %q %q %v %v", r.file, r2.file, view.opacity, view.opacity2)
	}
	if strings.Contains(strings.Join(r2.log[n:], ";"), "load") {
		t.Fatalf("b non si ricarica: %v", r2.log[n:])
	}
	// Ora la dissolvenza va dalla vista sopra a quella sotto.
	(*vis)[0].Cross = 0.25
	m.Tick(t0.Add(300 * time.Millisecond))
	if a0, a1 := view.opacity, view.opacity2; !near(a1, 0.75) || !near(a0*(1-a1), 0.25) {
		t.Fatalf("dissolvenza verso il basso: %v %v", a0, a1)
	}
	// Un altro visivo prende la finestra: il secondo player si ferma e la
	// sua vista torna trasparente.
	*vis = []core.VisualState{{Brightness: 1, CueID: "v", OutputID: "out", Kind: show.VisualImage, File: "x.png", Envelope: 1, Seq: 2}}
	m.Tick(t0.Add(400 * time.Millisecond))
	if r.file != "x.png" || r2.file != "" || !near(view.opacity2, 0) || !near(view.opacity, 1) {
		t.Fatalf("fine dello slideshow: %q %q %v %v", r.file, r2.file, view.opacity, view.opacity2)
	}
}

// Senza la seconda vista (Windows, X11) resta il cambio via nero con un solo
// player.
func TestSlideshowNoSecondView(t *testing.T) {
	vis := &[]core.VisualState{}
	view := &fakeView{fades: false, second: false}
	created := 0
	m := NewManager(func() ([]core.VisualState, []core.VisualState) { return *vis, nil },
		func(uintptr) (Renderer, error) { created++; return &fakeR{rate: 1, time: -1, view: view}, nil })
	m.Attach("out", view, 1920, 1080)
	if created != 1 {
		t.Fatalf("player creati: %d", created)
	}
}
