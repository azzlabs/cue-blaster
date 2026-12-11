package core

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/mediacache"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// fakeVideo simula libVLC: "estrae" l'audio copiando un WAV di prova;
// i file che finiscono in "-muto.mp4" non hanno audio. Con hold aperto
// l'estrazione aspetta.
type fakeVideo struct {
	t     *testing.T
	mu    sync.Mutex
	calls int
	hold  chan struct{}
}

func (f *fakeVideo) tools() VideoTools {
	return VideoTools{
		Extract: func(src, dst string, progress func(float64)) (float64, bool, error) {
			f.mu.Lock()
			f.calls++
			hold := f.hold
			f.mu.Unlock()
			progress(0.5)
			if hold != nil {
				<-hold
			}
			if filepath.Ext(src) != ".mp4" {
				return 0, false, errors.New("formato")
			}
			if len(src) > 9 && src[len(src)-9:] == "-muto.mp4" {
				return 3, false, nil
			}
			copyFile(f.t, filepath.Join(td, "tone-48k-stereo.wav"), dst)
			return 2, true, nil
		},
		Probe: func(string) (float64, error) { return 3, nil },
	}
}

func addVideo(t *testing.T, c *Core, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("video "+name), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{p}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	return cues[len(cues)-1].ID
}

func newVideoCore(t *testing.T) (*Core, *fakeVideo) {
	c, _ := newTestCore(t)
	mc, err := mediacache.Open(filepath.Join(t.TempDir(), "cache"), 0)
	if err != nil {
		t.Fatal(err)
	}
	c.SetMediaCache(mc)
	return c, &fakeVideo{t: t}
}

func TestVideoCueExtraction(t *testing.T) {
	c, fv := newVideoCore(t)
	id := addVideo(t, c, "clip.mp4")
	q := cue(c, id)
	if q.Kind() != show.KindVideo || !q.Visual.UseVideoAudio {
		t.Fatalf("cue video: %+v", q.Visual)
	}
	// Senza libVLC: non disponibile, e non parte.
	if st := c.Snapshot().Status[id]; st != StatusUnavailable {
		t.Fatalf("senza strumenti: %v", st)
	}
	if err := c.Execute(ToggleCue{ID: id}); !errors.Is(err, ErrVideoUnavailable) {
		t.Fatalf("avvio senza libVLC: %v", err)
	}

	fv.hold = make(chan struct{})
	c.SetVideoTools(fv.tools())
	eventually(t, "in estrazione", func() bool {
		s := c.Snapshot()
		return s.Status[id] == StatusExtracting && s.Extracting[id] == 0.5
	})
	close(fv.hold)
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q = cue(c, id)
	if d, ok := q.Duration(); !ok || d < 0.9 || d > 1.1 { // il WAV di prova dura 1 s
		t.Fatalf("durata dall'audio estratto: %v %v", d, ok)
	}
	eventually(t, "misura e forma d'onda", func() bool {
		q := cue(c, id)
		return q.LoudnessMeasured() && q.Analysis.Waveform != ""
	})

	// Un'altra cue sullo stesso video non estrae di nuovo; nemmeno un nuovo
	// nucleo con la stessa cache.
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{q.Visual.File}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	id2 := cues[len(cues)-1].ID
	eventually(t, "seconda pronta", func() bool { return c.Snapshot().Status[id2] == StatusReady })
	fv.mu.Lock()
	calls := fv.calls
	fv.mu.Unlock()
	if calls != 1 {
		t.Fatalf("estrazioni: %d", calls)
	}
}

func TestVideoCueMutedAndPlayback(t *testing.T) {
	c, fv := newVideoCore(t)
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "intro-muto.mp4")
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q := cue(c, id)
	if d, ok := q.Duration(); !ok || d != 3 {
		t.Fatalf("durata del video muto: %v %v", d, ok)
	}
	// Taglio: la traccia silenziosa si accorcia.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Start: ptr(1.0)}})
	eventually(t, "ripreparata", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if n := c.NextVisuals(); len(n) != 1 || n[0].CueID != id || n[0].FilePos != 1 {
		t.Fatalf("da pre-caricare: %+v", n)
	}
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	if n := c.NextVisuals(); len(n) != 0 {
		t.Fatalf("in riproduzione non si pre-carica: %+v", n)
	}
	v := c.Visuals()
	if len(v) != 1 || v[0].Kind != show.VisualVideo || v[0].FilePos < 1 {
		t.Fatalf("visivo video: %+v", v)
	}
	if live := c.Live(); len(live) != 1 || live[0].Length < 1.9 || live[0].Length > 2.1 {
		t.Fatalf("lunghezza della traccia: %+v", live)
	}

	// Audio e video insieme non si possono avere.
	af := filepath.Join(td, "tone-48k-stereo.wav")
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &af}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("audio su video: %v", err)
	}
}

func TestVideoStartWhileExtracting(t *testing.T) {
	c, fv := newVideoCore(t)
	fv.hold = make(chan struct{})
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "lungo.mp4")
	defer func() {
		close(fv.hold)
		eventually(t, "estratto", func() bool { return c.Snapshot().Status[id] == StatusReady })
	}()
	eventually(t, "in estrazione", func() bool { return c.Snapshot().Status[id] == StatusExtracting })
	ch := c.Subscribe()
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, EvWarning)
	if live := c.Live(); len(live) != 1 || live[0].Length != 3 {
		t.Fatalf("parte muto con la durata del video: %+v", live)
	}
}

func TestUseVideoAudioToggle(t *testing.T) {
	c, fv := newVideoCore(t)
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "clip.mp4")
	eventually(t, "misurata", func() bool { return cue(c, id).LoudnessMeasured() })
	off := false
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{UseVideoAudio: &off}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q := cue(c, id)
	if q.LoudnessMeasured() {
		t.Fatal("misura rimasta con la traccia silenziosa")
	}
	if d, ok := q.Duration(); !ok || d != 2 {
		t.Fatalf("durata del video: %v %v", d, ok)
	}
	_ = c.Execute(Undo{})
	if !cue(c, id).Visual.UseVideoAudio {
		t.Fatal("annulla")
	}
}
