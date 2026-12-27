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

// fakeVideo simulates libVLC: it "extracts" the audio by copying a test WAV;
// files ending in "-mute.mp4" have no audio. With hold open
// the extraction waits.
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
				return 0, false, errors.New("format")
			}
			if len(src) > 9 && src[len(src)-9:] == "-mute.mp4" {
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
	// Without libVLC: not available, and it does not start.
	if st := c.Snapshot().Status[id]; st != StatusUnavailable {
		t.Fatalf("without tools: %v", st)
	}
	if err := c.Execute(ToggleCue{ID: id}); !errors.Is(err, ErrVideoUnavailable) {
		t.Fatalf("start without libVLC: %v", err)
	}

	fv.hold = make(chan struct{})
	c.SetVideoTools(fv.tools())
	eventually(t, "extracting", func() bool {
		s := c.Snapshot()
		return s.Status[id] == StatusExtracting && s.Extracting[id] == 0.5
	})
	close(fv.hold)
	eventually(t, "ready", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q = cue(c, id)
	if d, ok := q.Duration(); !ok || d < 0.9 || d > 1.1 { // the test WAV lasts 1 s
		t.Fatalf("duration from the extracted audio: %v %v", d, ok)
	}
	eventually(t, "measurement and waveform", func() bool {
		q := cue(c, id)
		return q.LoudnessMeasured() && q.Analysis.Waveform != ""
	})

	// Another cue on the same video does not extract again; nor does a new
	// core with the same cache.
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: []string{q.Visual.File}}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	id2 := cues[len(cues)-1].ID
	eventually(t, "second ready", func() bool { return c.Snapshot().Status[id2] == StatusReady })
	fv.mu.Lock()
	calls := fv.calls
	fv.mu.Unlock()
	if calls != 1 {
		t.Fatalf("extractions: %d", calls)
	}
}

func TestVideoCueMutedAndPlayback(t *testing.T) {
	c, fv := newVideoCore(t)
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "intro-mute.mp4")
	eventually(t, "ready", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q := cue(c, id)
	if d, ok := q.Duration(); !ok || d != 3 {
		t.Fatalf("duration of the silent video: %v %v", d, ok)
	}
	// Trim: the silent track gets shorter.
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Start: ptr(1.0)}})
	eventually(t, "prepared again", func() bool { return c.Snapshot().Status[id] == StatusReady })
	if n := c.NextVisuals(); len(n) != 1 || n[0].CueID != id || n[0].FilePos != 1 {
		t.Fatalf("to preload: %+v", n)
	}
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	if n := c.NextVisuals(); len(n) != 0 {
		t.Fatalf("no preloading while playing: %+v", n)
	}
	v := c.Visuals()
	if len(v) != 1 || v[0].Kind != show.VisualVideo || v[0].FilePos < 1 {
		t.Fatalf("video visual: %+v", v)
	}
	if live := c.Live(); len(live) != 1 || live[0].Length < 1.9 || live[0].Length > 2.1 {
		t.Fatalf("track length: %+v", live)
	}

	// Audio and video together are not allowed.
	af := filepath.Join(td, "tone-48k-stereo.wav")
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &af}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("audio su video: %v", err)
	}
}

func TestVideoStartWhileExtracting(t *testing.T) {
	c, fv := newVideoCore(t)
	fv.hold = make(chan struct{})
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "long.mp4")
	defer func() {
		close(fv.hold)
		eventually(t, "extracted", func() bool { return c.Snapshot().Status[id] == StatusReady })
	}()
	eventually(t, "extracting", func() bool { return c.Snapshot().Status[id] == StatusExtracting })
	ch := c.Subscribe()
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, EvWarning)
	if live := c.Live(); len(live) != 1 || live[0].Length != 3 {
		t.Fatalf("starts muted with the video duration: %+v", live)
	}
}

func TestUseVideoAudioToggle(t *testing.T) {
	c, fv := newVideoCore(t)
	c.SetVideoTools(fv.tools())
	id := addVideo(t, c, "clip.mp4")
	eventually(t, "measured", func() bool { return cue(c, id).LoudnessMeasured() })
	off := false
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{UseVideoAudio: &off}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "ready", func() bool { return c.Snapshot().Status[id] == StatusReady })
	q := cue(c, id)
	if q.LoudnessMeasured() {
		t.Fatal("measurement left with the silent track")
	}
	if d, ok := q.Duration(); !ok || d != 2 {
		t.Fatalf("video duration: %v %v", d, ok)
	}
	_ = c.Execute(Undo{})
	if !cue(c, id).Visual.UseVideoAudio {
		t.Fatal("undo")
	}
}
