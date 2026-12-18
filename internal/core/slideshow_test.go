package core

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// slideFolder crea una cartella con le immagini indicate, più file da
// ignorare (sottocartella, file nascosto, non immagine).
func slideFolder(t *testing.T, names ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Foto foyer")
	for _, n := range names {
		writePNG(t, filepath.Join(dir, n))
	}
	writePNG(t, filepath.Join(dir, "sotto", "x.png"))
	writePNG(t, filepath.Join(dir, ".nascosta.png"))
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func addSlideshow(t *testing.T, c *Core, dir string) string {
	t.Helper()
	if err := c.Execute(AddSlideshow{CollectionID: firstCollection(c).ID, Folder: dir}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	return cues[len(cues)-1].ID
}

func TestAddSlideshow(t *testing.T) {
	c, _ := newTestCore(t)
	dir := slideFolder(t, "10.png", "2.png", "1.jpg")
	id := addSlideshow(t, c, dir)
	q := cue(c, id)
	if q.Kind() != show.KindSlideshow || q.Name != "Foto foyer" || q.Visual.File != dir || q.Loop {
		t.Fatalf("cue: %+v %+v", q, q.Visual)
	}
	s := c.Snapshot()
	if len(s.Show.Settings.VideoOutputs) != 1 {
		t.Fatal("la prima cue visiva crea la finestra")
	}
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if n := c.Snapshot().Slides[id]; n != 3 {
		t.Fatalf("immagini: %d", n)
	}
	if err := c.Execute(AddSlideshow{CollectionID: firstCollection(c).ID, Folder: filepath.Join(dir, "1.jpg")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("un file non è una cartella: %v", err)
	}
	_ = c.Execute(Undo{})
	if s := c.Snapshot().Show; len(firstCollection(c).Cues) != 0 || len(s.Settings.VideoOutputs) != 0 {
		t.Fatal("annulla in un passo")
	}
}

func TestSlideshowPlayback(t *testing.T) {
	c, eng := newTestCore(t)
	dir := slideFolder(t, "b.png", "a.png")
	id := addSlideshow(t, c, dir)
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{
		SlideDuration: ptr(0.5), SlideCrossfade: ptr(0.2), SlideLoop: ptr(false), FadeIn: ptr(0.0), FadeOut: ptr(0.0)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if d, ok := cue(c, id).SlideshowDuration(2); !ok || d != 1 {
		t.Fatalf("durata senza loop: %v %v", d, ok)
	}
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	render(eng, 0.1)
	v := c.Visuals()
	if len(v) != 1 || v[0].Kind != show.VisualSlideshow || v[0].File != a || v[0].NextFile != b || v[0].Cross != 0 {
		t.Fatalf("prima immagine: %+v", v)
	}
	render(eng, 0.3) // 0,4 s: a metà della dissolvenza
	if v := c.Visuals(); v[0].File != a || v[0].Cross < 0.3 || v[0].Cross > 0.7 {
		t.Fatalf("dissolvenza: %+v", v[0])
	}
	render(eng, 0.2) // 0,6 s: seconda e ultima, senza successiva
	if v := c.Visuals(); v[0].File != b || v[0].NextFile != "" || v[0].Cross != 0 {
		t.Fatalf("seconda: %+v", v[0])
	}
	render(eng, 0.5) // 1,1 s: senza loop finisce
	eventually(t, "fine", func() bool { return !c.Snapshot().Active[id] })

	// In loop dura finché non viene fermato e ricomincia dalla prima.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{SlideLoop: ptr(true)}})
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 1.1)
	if v := c.Visuals(); len(v) != 1 || v[0].File != a {
		t.Fatalf("loop: %+v", v)
	}
	if l := c.Live(); len(l) != 1 || l[0].Length != 0 {
		t.Fatalf("in loop: durata infinita: %+v", l)
	}
	// Un salto mostra subito l'immagine giusta.
	if err := c.Execute(SeekCue{ID: id, Position: 0.7}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.05)
	eventually(t, "salto", func() bool { v := c.Visuals(); return len(v) == 1 && v[0].File == b })
	_ = c.Execute(CutAll{})
}

func TestSlideshowFolderProblems(t *testing.T) {
	c, _ := newTestCore(t)
	empty := filepath.Join(t.TempDir(), "vuota")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	id := addSlideshow(t, c, empty)
	eventually(t, "errore", func() bool { return c.Snapshot().Status[id] == StatusError })
	if err := c.Execute(ToggleCue{ID: id}); !errors.Is(err, ErrNoImages) {
		t.Fatalf("cartella vuota: %v", err)
	}

	// Anche con l'audio una cartella senza immagini non parte.
	tone := filepath.Join(td, "tone-48k-stereo.wav")
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &tone}})
	if k := cue(c, id).Kind(); k != show.KindSlideshowAudio {
		t.Fatalf("tipo: %s", k)
	}
	if err := c.Execute(ToggleCue{ID: id}); !errors.Is(err, ErrNoImages) {
		t.Fatalf("con audio: %v", err)
	}

	// Cartella mancante: "mancante", ricollegabile.
	dir := slideFolder(t, "a.png")
	id2 := addSlideshow(t, c, dir)
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id2] == StatusReady })
	moved := filepath.Join(t.TempDir(), "spostate", filepath.Base(dir))
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	c.RefreshSlides(id2)
	if st := c.Snapshot().Status[id2]; st != StatusMissing {
		t.Fatalf("mancante: %v", st)
	}
	if got := c.MissingFiles(); len(got) != 1 || got[0] != id2 {
		t.Fatalf("file mancanti: %v", got)
	}
	if err := c.Execute(RelinkMissing{Folder: filepath.Dir(filepath.Dir(moved))}); err != nil {
		t.Fatal(err)
	}
	if f := cue(c, id2).Visual.File; f != moved {
		t.Fatalf("ricollegata: %s", f)
	}
	eventually(t, "di nuovo pronta", func() bool { return c.Snapshot().Status[id2] == StatusReady })
}

func TestSlideshowWithAudio(t *testing.T) {
	c, eng := newTestCore(t)
	dir := slideFolder(t, "a.png", "b.png")
	id := addSlideshow(t, c, dir)
	tone := filepath.Join(td, "tone-48k-stereo.wav") // 1 s
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &tone, SlideDuration: ptr(0.5),
		SlideCrossfade: ptr(0.0), SlideLoop: ptr(false), FadeIn: ptr(0.0)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.6)
	if v := c.Visuals(); len(v) != 1 || v[0].File != filepath.Join(dir, "b.png") {
		t.Fatalf("seconda sopra la musica: %+v", v)
	}
	render(eng, 0.2) // l'ultima resta finché c'è la musica
	if v := c.Visuals(); len(v) != 1 || v[0].File != filepath.Join(dir, "b.png") {
		t.Fatalf("ultima: %+v", v)
	}
	_ = c.Execute(CutAll{})
}

func TestSlideFieldsValidation(t *testing.T) {
	c, _ := newTestCore(t)
	id := addSlideshow(t, c, slideFolder(t, "a.png"))
	for _, f := range []CueFields{{SlideDuration: ptr(0.1)}, {SlideCrossfade: ptr(-1.0)}, {SlideshowFolder: ptr("")}} {
		if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: f}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: %v", f, err)
		}
	}
	// Un'immagine diventa slideshow e viceversa.
	img := addImages(t, c, 1)[0]
	dir := slideFolder(t, "x.png")
	_ = c.Execute(UpdateCues{IDs: []string{img}, Fields: CueFields{SlideshowFolder: &dir}})
	if q := cue(c, img); q.Kind() != show.KindSlideshow || q.Visual.File != dir {
		t.Fatalf("immagine → slideshow: %+v", q.Visual)
	}
	_ = c.Execute(Undo{})
	if q := cue(c, img); q.Kind() != show.KindImage {
		t.Fatalf("annulla: %+v", q.Visual)
	}
}

// Avanti e indietro a mano: mettono in pausa, dissolvono con l'orologio di
// sistema, e la pausa riprende lo scorrimento automatico dall'immagine scelta.
func TestSlideshowStep(t *testing.T) {
	c, eng := newTestCore(t)
	dir := slideFolder(t, "a.png", "b.png", "c.png")
	id := addSlideshow(t, c, dir)
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{SlideDuration: ptr(1.0), SlideCrossfade: ptr(0.4),
		FadeIn: ptr(0.0), FadeOut: ptr(0.0)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	clock := time.Now()
	c.play.now = func() time.Time { return clock }
	img := func(n string) string { return filepath.Join(dir, n) }
	if err := c.Execute(StepSlideshow{Delta: 1}); !errors.Is(err, ErrNoSlideshow) {
		t.Fatalf("niente in riproduzione: %v", err)
	}
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.1)
	if l := c.Live(); len(l) != 1 || !l[0].Slideshow {
		t.Fatalf("riga dello slideshow: %+v", l)
	}

	if err := c.Execute(StepSlideshow{Delta: 1}); err != nil { // "" = l'ultimo avviato
		t.Fatal(err)
	}
	render(eng, 0.05)
	clock = clock.Add(200 * time.Millisecond)
	v := c.Visuals()
	if len(v) != 1 || !v[0].Paused || v[0].File != img("a.png") || v[0].NextFile != img("b.png") ||
		v[0].Cross < 0.45 || v[0].Cross > 0.55 {
		t.Fatalf("a metà del cambio a mano: %+v", v)
	}
	clock = clock.Add(300 * time.Millisecond)
	if v := c.Visuals(); v[0].File != img("b.png") || v[0].Cross != 0 {
		t.Fatalf("dopo il cambio: %+v", v[0])
	}
	// In pausa resta (anche oltre il tempo per immagine).
	render(eng, 1.5)
	if v := c.Visuals(); v[0].File != img("b.png") {
		t.Fatalf("in pausa: %+v", v[0])
	}
	// Indietro due volte: in loop dalla prima si va all'ultima.
	_ = c.Execute(StepSlideshow{ID: id, Delta: -1})
	render(eng, 0.05)
	_ = c.Execute(StepSlideshow{ID: id, Delta: -1})
	render(eng, 0.05)
	clock = clock.Add(time.Second)
	if v := c.Visuals(); v[0].File != img("c.png") {
		t.Fatalf("indietro in loop: %+v", v[0])
	}
	// Pausa: riprende l'automatico da c, con il suo tempo pieno.
	_ = c.Execute(PauseCue{ID: id})
	render(eng, 0.5)
	if v := c.Visuals(); v[0].Paused || v[0].File != img("c.png") {
		t.Fatalf("ripresa: %+v", v[0])
	}
	render(eng, 0.6)
	if v := c.Visuals(); v[0].File != img("a.png") {
		t.Fatalf("dopo c viene a: %+v", v[0])
	}

	// Senza loop ci si ferma alla prima e all'ultima.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{SlideLoop: ptr(false)}})
	_ = c.Execute(StepSlideshow{ID: id, Delta: -1})
	render(eng, 0.05)
	_ = c.Execute(StepSlideshow{ID: id, Delta: -1})
	render(eng, 0.05)
	clock = clock.Add(time.Second)
	if v := c.Visuals(); v[0].File != img("a.png") {
		t.Fatalf("senza loop si resta sulla prima: %+v", v[0])
	}
	_ = c.Execute(CutAll{})
}

// Con l'audio la musica non si sposta: cambia solo l'immagine.
func TestSlideshowStepWithAudio(t *testing.T) {
	c, eng := newTestCore(t)
	dir := slideFolder(t, "a.png", "b.png", "c.png")
	id := addSlideshow(t, c, dir)
	tone := filepath.Join(td, "tone-48k-stereo.wav")
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &tone, SlideDuration: ptr(0.5),
		SlideCrossfade: ptr(0.0), FadeIn: ptr(0.0)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.2)
	before := c.Live()[0].Position
	_ = c.Execute(StepSlideshow{ID: id, Delta: 2})
	render(eng, 0.05)
	l := c.Live()[0]
	if l.State != engine.StatePaused || math.Abs(l.Position-before) > 0.06 {
		t.Fatalf("la musica non salta: %v → %+v", before, l)
	}
	if v := c.Visuals(); v[0].File != filepath.Join(dir, "c.png") {
		t.Fatalf("immagine scelta: %+v", v[0])
	}
	// Alla ripresa le immagini proseguono da c (poi, in loop, a).
	_ = c.Execute(PauseCue{ID: id})
	render(eng, 0.2)
	if v := c.Visuals(); v[0].File != filepath.Join(dir, "c.png") {
		t.Fatalf("ripresa da c: %+v", v[0])
	}
	render(eng, 0.35)
	if v := c.Visuals(); v[0].File != filepath.Join(dir, "a.png") {
		t.Fatalf("poi a: %+v", v[0])
	}
	_ = c.Execute(CutAll{})
}
