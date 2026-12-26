package core

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

const td = "../../testdata"

// newTestCore crea un nucleo con un motore vero ma senza dispositivo: i test
// fanno avanzare il tempo chiamando render.
func newTestCore(t *testing.T) (*Core, *engine.Engine) {
	t.Helper()
	eng := engine.New(48000)
	c := New(nil, "Prova", "Collezione 1")
	c.SetMixer(eng)
	t.Cleanup(func() { c.Close(); eng.Close() })
	return c, eng
}

func render(eng *engine.Engine, seconds float64) {
	buf := make([]float32, 512*engine.Channels)
	for range int(seconds * 48000 / 512) {
		eng.Render(buf)
		time.Sleep(50 * time.Microsecond) // lascia lavorare lettori e pump
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func firstCollection(c *Core) *show.Collection { return c.Snapshot().Show.Collections[0] }

// waitReady aspetta che le cue siano pronte, cioè che la preparazione in
// background sia finita. Prima di cancellare un file nei test serve: la
// preparazione che finisce dopo rimetterebbe la cue "pronta", e su Windows
// il file ancora aperto non si cancella.
func waitReady(t *testing.T, c *Core, ids ...string) {
	t.Helper()
	eventually(t, "cue pronte", func() bool {
		st := c.Snapshot().Status
		for _, id := range ids {
			if st[id] != StatusReady {
				return false
			}
		}
		return true
	})
}

// removeFile cancella path, riprovando finché serve: su Windows un file
// ancora aperto (dalla forma d'onda calcolata dopo la preparazione) non si
// può cancellare.
func removeFile(t *testing.T, path string) {
	t.Helper()
	eventually(t, "cancellazione di "+filepath.Base(path), func() bool { return os.Remove(path) == nil })
}

// removeAll è come removeFile per una cartella intera.
func removeAll(t *testing.T, path string) {
	t.Helper()
	eventually(t, "cancellazione di "+filepath.Base(path), func() bool { return os.RemoveAll(path) == nil })
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}

func TestAddFolderSortsAndPrepares(t *testing.T) {
	c, _ := newTestCore(t)
	col := firstCollection(c)
	if err := c.Execute(AddFiles{CollectionID: col.ID, Paths: []string{td}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	names := []string{}
	for _, q := range cues {
		names = append(names, q.Name)
	}
	want := []string{"not-audio", "tone-44k-stereo", "tone-44k-stereo", "tone-48k-mono", "tone-48k-stereo", "tone-48k-stereo"}
	if len(names) != len(want) {
		t.Fatalf("cue aggiunte: %v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("ordine: %v", names)
		}
	}
	if cues[0].Number != "1" || cues[5].Number != "6" {
		t.Fatal("numerazione progressiva")
	}

	// La preparazione in background porta le cue a pronte (o errore per il file non audio).
	eventually(t, "preparazione", func() bool {
		s := c.Snapshot()
		for _, q := range s.Show.Collections[0].Cues {
			if st := s.Status[q.ID]; st != StatusReady && st != StatusError {
				return false
			}
		}
		return true
	})
	s := c.Snapshot()
	if s.Status[cues[0].ID] != StatusError {
		t.Fatal("not-audio.mp3 deve risultare in errore")
	}
	q := s.Show.Collections[0].Cues[4]
	if d, ok := q.Duration(); !ok || d < 0.99 || d > 1.01 {
		t.Fatalf("durata dall'analisi: %v %v", d, ok)
	}
	if !s.Dirty {
		t.Fatal("aggiungere cue rende lo show modificato")
	}
}

func TestIgnoredFiles(t *testing.T) {
	c, _ := newTestCore(t)
	err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{"/tmp/x.txt", filepath.Join(td, "tone-48k-mono.wav")}})
	var ign *IgnoredFilesError
	if !errors.As(err, &ign) || len(ign.Files) != 1 {
		t.Fatalf("errore %v", err)
	}
	if len(firstCollection(c).Cues) != 1 {
		t.Fatal("il file supportato va aggiunto comunque")
	}
}

func TestToggleStartsAndStops(t *testing.T) {
	c, eng := newTestCore(t)
	col := firstCollection(c)
	_ = c.Execute(AddFiles{CollectionID: col.ID, Paths: []string{filepath.Join(td, "tone-48k-stereo.wav")}})
	id := firstCollection(c).Cues[0].ID

	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	if !c.Snapshot().Active[id] {
		t.Fatal("dopo il primo toggle la cue è attiva")
	}
	render(eng, 0.1)
	live := c.Live()
	if len(live) != 1 || live[0].CueID != id || live[0].Position <= 0 {
		t.Fatalf("stato live: %+v", live)
	}

	_ = c.Execute(ToggleCue{ID: id}) // stop con fade-out (2 s di default, ma la cue dura 1 s)
	if c.Live()[0].State != engine.StateFadingOut {
		t.Fatalf("dopo lo stop la cue è in fade-out, ho %v", c.Live()[0].State)
	}
	_ = c.Execute(ToggleCue{ID: id}) // in fade-out: stop secco
	render(eng, 0.05)
	eventually(t, "fine della cue", func() bool { return !c.Snapshot().Active[id] })
}

func TestCueEndsNaturally(t *testing.T) {
	c, eng := newTestCore(t)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{filepath.Join(td, "tone-48k-mono.wav")}})
	id := firstCollection(c).Cues[0].ID
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 1.2)
	eventually(t, "fine naturale", func() bool { return !c.Snapshot().Active[id] })
}

func TestMissingFile(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "sparira.wav")
	copyFile(t, filepath.Join(td, "tone-48k-mono.wav"), f)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{f}})
	id := firstCollection(c).Cues[0].ID
	waitReady(t, c, id)
	removeFile(t, f)
	err := c.Execute(ToggleCue{ID: id})
	if !errors.Is(err, ErrMissingFile) {
		t.Fatalf("errore %v, voglio ErrMissingFile", err)
	}
	if c.Snapshot().Status[id] != StatusMissing {
		t.Fatal("la cue va segnata come mancante")
	}
}

func TestSaveAndReopenWithRelativePaths(t *testing.T) {
	c, _ := newTestCore(t)
	dir := t.TempDir()
	media := filepath.Join(dir, "audio", "tono.wav")
	copyFile(t, filepath.Join(td, "tone-48k-stereo.wav"), media)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{media}})
	eventually(t, "preparazione", func() bool {
		s := c.Snapshot()
		return s.Status[s.Show.Collections[0].Cues[0].ID] == StatusReady
	})

	if err := c.Execute(SaveShow{}); !errors.Is(err, ErrNoPath) {
		t.Fatalf("salvare uno show nuovo senza percorso: %v", err)
	}
	path := filepath.Join(dir, "spettacolo") // l'estensione viene aggiunta
	if err := c.Execute(SaveShow{Path: path}); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	if s.Path != path+show.Extension || s.Dirty {
		t.Fatalf("dopo il salvataggio: path %q dirty %v", s.Path, s.Dirty)
	}

	c2, _ := newTestCore(t)
	if err := c2.Execute(OpenShow{Path: s.Path}); err != nil {
		t.Fatal(err)
	}
	q := firstCollection(c2).Cues[0]
	if *q.AudioFile != media {
		t.Fatalf("in memoria il percorso è assoluto: %q", *q.AudioFile)
	}
	if d, ok := q.Duration(); !ok || d < 0.99 {
		t.Fatal("la durata salvata nell'analisi va riletta")
	}
}

func TestCollectionsAndOrdering(t *testing.T) {
	c, _ := newTestCore(t)
	_ = c.Execute(AddCollection{Name: "Effetti"})
	_ = c.Execute(AddCollection{Name: "Sala"})
	s := c.Snapshot().Show
	sala := s.Collections[2].ID
	_ = c.Execute(MoveCollection{ID: sala, Delta: -2})
	_ = c.Execute(RenameCollection{ID: sala, Name: "  Musiche di sala "})
	s = c.Snapshot().Show
	if s.Collections[0].Name != "Musiche di sala" || s.Collections[1].Name != "Collezione 1" {
		t.Fatalf("ordine/nome: %s, %s", s.Collections[0].Name, s.Collections[1].Name)
	}

	files := []string{filepath.Join(td, "tone-48k-mono.wav"), filepath.Join(td, "tone-48k-stereo.wav")}
	_ = c.Execute(AddFiles{CollectionID: sala, Paths: files})
	cues := c.Snapshot().Show.Collections[0].Cues
	_ = c.Execute(MoveCue{ID: cues[1].ID, Delta: -5}) // oltre l'inizio: si ferma in cima
	cues2 := c.Snapshot().Show.Collections[0].Cues
	if cues2[0].ID != cues[1].ID {
		t.Fatal("la cue va spostata in cima")
	}
	// Inserimento dopo una cue specifica.
	_ = c.Execute(AddFiles{CollectionID: sala, AfterCueID: cues2[0].ID, Paths: files[:1]})
	if got := c.Snapshot().Show.Collections[0].Cues[1].Name; got != "tone-48k-mono" {
		t.Fatalf("inserimento dopo la selezione: %s", got)
	}

	_ = c.Execute(RemoveCollection{ID: sala})
	if len(c.Snapshot().Show.Collections) != 2 {
		t.Fatal("collezione non eliminata")
	}
}

func TestRemovePlayingCueAndStopAll(t *testing.T) {
	c, eng := newTestCore(t)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{
		filepath.Join(td, "tone-48k-stereo.wav"), filepath.Join(td, "tone-44k-stereo.flac"),
	}})
	cues := firstCollection(c).Cues
	_ = c.Execute(ToggleCue{ID: cues[0].ID})
	_ = c.Execute(ToggleCue{ID: cues[1].ID})
	render(eng, 0.05)
	if len(c.Live()) != 2 {
		t.Fatal("due cue insieme")
	}
	_ = c.Execute(RemoveCues{IDs: []string{cues[0].ID}})
	render(eng, 0.05)
	eventually(t, "cue rimossa fermata", func() bool { return len(c.Live()) == 1 })

	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "stop secco di tutto", func() bool { return len(c.Snapshot().Active) == 0 })
}

func TestSetMixerReplacesClips(t *testing.T) {
	c, _ := newTestCore(t)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{filepath.Join(td, "tone-48k-mono.wav")}})
	id := firstCollection(c).Cues[0].ID
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })

	eng2 := engine.New(44100)
	defer eng2.Close()
	c.SetMixer(eng2)
	eventually(t, "pronta alla nuova frequenza", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
}

func TestNewShowResets(t *testing.T) {
	c, _ := newTestCore(t)
	_ = c.Execute(AddCollection{Name: "X"})
	_ = c.Execute(NewShow{Name: "Nuovo", FirstCollection: "Collezione 1"})
	s := c.Snapshot()
	if len(s.Show.Collections) != 1 || s.Dirty || s.Path != "" || s.Show.Name != "Nuovo" {
		t.Fatalf("nuovo show: %+v", s)
	}
}

func TestSeekCue(t *testing.T) {
	c, eng := newTestCore(t)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{filepath.Join(td, "tone-48k-stereo.wav")}})
	id := firstCollection(c).Cues[0].ID
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.05)
	if err := c.Execute(SeekCue{ID: id, Position: 0.5}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.05)
	live := c.Live()
	if len(live) != 1 || live[0].Position < 0.5 || live[0].Position > 0.6 {
		t.Fatalf("posizione dopo il seek: %+v", live)
	}
	// Una cue ferma: nessun errore, nessun effetto.
	if err := c.Execute(SeekCue{ID: "nessuna", Position: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestDefaults(t *testing.T) {
	c, _ := newTestCore(t)
	d := FactoryDefaults()
	d.Show = ShowDefaults{LoudnessTargetLUFS: -23, PanicFade: 0.5, FadeIn: 1, FadeOut: 3, Limiter: false}
	d.Cue.VolumeDB, d.Cue.FadeCurve, d.Cue.Follow, d.Cue.FollowOverlap = -6, "linear", true, 1.5
	dur := 5.0
	d.Cue.ImageDuration, d.Cue.UseVideoAudio, d.OutputFit = &dur, false, show.FitCover
	c.SetDefaults(d)
	_ = c.Execute(NewShow{Name: "N", FirstCollection: "C"})
	st := c.Snapshot().Show.Settings
	if st.LoudnessTargetLUFS != -23 || st.PanicFade != 0.5 || st.DefaultFadeIn != 1 || st.DefaultFadeOut != 3 || st.Outputs.Main.Limiter {
		t.Fatalf("impostazioni del nuovo show: %+v", st)
	}
	img := filepath.Join(t.TempDir(), "a.png")
	copyFile(t, filepath.Join(td, "..", "cmd", "cueblaster", "Icon.png"), img)
	_ = c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{filepath.Join(td, "tone-48k-mono.wav"), img}})
	cues := firstCollection(c).Cues
	a, i := cues[0], cues[1]
	if a.VolumeDB != -6 || a.FadeCurve != "linear" || a.Follow != show.FollowAfter || a.FollowOverlap != 1.5 || a.FadeIn != 1 || a.FadeOut != 3 {
		t.Fatalf("cue audio: %+v", a)
	}
	if i.Visual.ImageDuration == nil || *i.Visual.ImageDuration != 5 || i.Visual.UseVideoAudio {
		t.Fatalf("cue immagine: %+v", i.Visual)
	}
	if o := c.Snapshot().Show.Settings.VideoOutputs; len(o) != 1 || o[0].Fit != show.FitCover {
		t.Fatalf("finestra: %+v", o)
	}
}

func TestExclusivity(t *testing.T) {
	c, eng := newTestCore(t)
	col := firstCollection(c).ID
	_ = c.Execute(AddFiles{CollectionID: col, Paths: []string{
		filepath.Join(td, "tone-48k-stereo.wav"), filepath.Join(td, "tone-44k-stereo.flac"), filepath.Join(td, "tone-48k-mono.wav"),
	}})
	cues := firstCollection(c).Cues
	a, b, x := cues[0].ID, cues[1].ID, cues[2].ID
	// Le cue nuove si fermano quando ne parte un'altra (default).
	if !cues[0].StopOnOtherStart || cues[0].StopOthers {
		t.Fatalf("default dell'esclusività: %+v", cues[0])
	}
	off, on := false, true
	_ = c.Execute(UpdateCues{IDs: []string{a, b}, Fields: CueFields{StopOnOtherStart: &off}})
	_ = c.Execute(ToggleCue{ID: a})
	_ = c.Execute(ToggleCue{ID: b})
	render(eng, 0.05)
	if len(c.Live()) != 2 {
		t.Fatal("senza esclusività due cue suonano insieme")
	}
	// x ferma tutte le altre.
	_ = c.Execute(UpdateCues{IDs: []string{x}, Fields: CueFields{StopOthers: &on}})
	_ = c.Execute(ToggleCue{ID: x})
	s := c.Snapshot()
	if !s.Active[x] || !c.play.stopping[a] || !c.play.stopping[b] {
		t.Fatalf("stop delle altre: active=%v", s.Active)
	}
	render(eng, 3)
	eventually(t, "a e b fermate", func() bool { return !c.Snapshot().Active[a] && !c.Snapshot().Active[b] })
	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "tutto fermo", func() bool { return len(c.Snapshot().Active) == 0 })
	// a con "si ferma se ne parte un'altra": parte b, a si ferma.
	_ = c.Execute(UpdateCues{IDs: []string{a}, Fields: CueFields{StopOnOtherStart: &on}})
	_ = c.Execute(UpdateCues{IDs: []string{x}, Fields: CueFields{StopOthers: &off, StopOnOtherStart: &off}})
	_ = c.Execute(ToggleCue{ID: a})
	_ = c.Execute(ToggleCue{ID: b})
	if !c.play.stopping[a] || c.play.stopping[x] {
		t.Fatal("a doveva fermarsi, x no")
	}
}

func TestCollectionBackground(t *testing.T) {
	c, _ := newTestCore(t)
	col := firstCollection(c).ID
	if err := c.Execute(SetCollectionBackground{ID: col, File: "/x/audio.wav"}); err == nil {
		t.Fatal("un file audio non è uno sfondo")
	}
	if err := c.Execute(SetCollectionBackground{ID: col, File: "/x/logo.png"}); err != nil {
		t.Fatal(err)
	}
	b, ok := c.BackdropOf(col)
	outs := c.Snapshot().Show.Settings.VideoOutputs
	if !ok || len(outs) != 1 || b.OutputID != outs[0].ID || b.Kind != show.VisualImage || b.Fit != show.FitContain {
		t.Fatalf("sfondo: %+v %v (finestre %d)", b, ok, len(outs))
	}
	_ = c.Execute(Undo{})
	if _, ok := c.BackdropOf(col); ok {
		t.Fatal("annulla")
	}
}
