package core

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// writePNG creates a small test image.
func writePNG(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return path
}

func addImages(t *testing.T, c *Core, n int) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i := range n {
		paths = append(paths, writePNG(t, filepath.Join(dir, string(rune('a'+i))+".png")))
	}
	before := len(firstCollection(c).Cues)
	if err := c.Execute(AddFiles{CollectionID: firstCollection(c).ID, Paths: paths}); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, q := range firstCollection(c).Cues[before:] {
		ids = append(ids, q.ID)
	}
	return ids
}

func TestAddImagesCreatesOutput(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addImages(t, c, 2)
	s := c.Snapshot().Show
	if len(s.Settings.VideoOutputs) != 1 || s.Settings.VideoOutputs[0].Name != "Output 1" ||
		s.Settings.VideoOutputs[0].Fit != show.FitContain || !s.Settings.VideoOutputs[0].OpenOnLoad {
		t.Fatalf("window created: %+v", s.Settings.VideoOutputs)
	}
	q := cue(c, ids[0])
	if q.Kind() != show.KindImage || q.Visual.Kind != show.VisualImage || q.AudioFile != nil || q.Name != "a" {
		t.Fatalf("image cue: %+v %+v", q, q.Visual)
	}
	if _, ok := q.Duration(); ok {
		t.Fatal("without a duration: until stopped")
	}
	eventually(t, "ready", func() bool { return c.Snapshot().Status[ids[0]] == StatusReady })

	// A single undo step removes cue and window; the second addition does not
	// create another window.
	_ = c.Execute(Undo{})
	if s := c.Snapshot().Show; len(s.Settings.VideoOutputs) != 0 || len(firstCollection(c).Cues) != 0 {
		t.Fatal("undo")
	}
	_ = c.Execute(Redo{})
	addImages(t, c, 1)
	if n := len(c.Snapshot().Show.Settings.VideoOutputs); n != 1 {
		t.Fatalf("windows: %d", n)
	}
}

func TestImageCuePlayback(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addImages(t, c, 3)
	d := 0.5
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{ImageDuration: &d, FadeIn: ptr(0.2), FadeOut: ptr(0.0),
		Follow: ptr(show.FollowAfter)}})
	if dur, ok := cue(c, ids[0]).Duration(); !ok || dur != 0.5 {
		t.Fatalf("duration: %v %v", dur, ok)
	}
	eventually(t, "ready", func() bool { return c.Snapshot().Status[ids[0]] == StatusReady })

	if err := c.Execute(ToggleCue{ID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.1)
	v := c.Visuals()
	out := c.Snapshot().Show.Settings.VideoOutputs[0].ID
	if len(v) != 1 || v[0].CueID != ids[0] || v[0].OutputID != out || v[0].Kind != show.VisualImage ||
		v[0].Fit != show.FitContain || v[0].Envelope < 0.3 || v[0].Envelope > 0.7 {
		t.Fatalf("visual halfway through the fade-in: %+v", v)
	}
	// It ends after 0.5 s and, chained, starts the second.
	render(eng, 0.6)
	eventually(t, "chaining", func() bool {
		v := c.Visuals()
		return len(v) == 1 && v[0].CueID == ids[1]
	})

	// A new cue on the same window stops the one that was there.
	first := c.Visuals()[0].Seq
	_ = c.Execute(ToggleCue{ID: ids[2]})
	v = c.Visuals()
	if len(v) != 2 {
		t.Fatalf("visuals: %+v", v)
	}
	for _, x := range v {
		switch x.CueID {
		case ids[1]:
			if !x.Stopping || x.Seq != first {
				t.Fatalf("the previous one stops: %+v", x)
			}
		case ids[2]:
			if x.Stopping || x.Seq <= first {
				t.Fatalf("the new one wins: %+v", x)
			}
		}
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "no visual", func() bool { return len(c.Visuals()) == 0 })
}

func TestVisualFieldEdits(t *testing.T) {
	c, _ := newTestCore(t)
	audio := addTones(t, c, 1)[0]
	img := writePNG(t, filepath.Join(t.TempDir(), "logo.png"))

	// Image added to an audio cue: image + audio.
	if err := c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{VisualFile: &img}}); err != nil {
		t.Fatal(err)
	}
	if q := cue(c, audio); q.Kind() != show.KindImageAudio || q.Visual.File != img {
		t.Fatalf("image + audio: %+v", q.Visual)
	}
	_ = c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{VisualFit: ptr(show.FitCover), VisualOutput: ptr("x")}})
	q := cue(c, audio)
	if *q.Visual.Fit != show.FitCover || *q.Visual.Output != "x" {
		t.Fatalf("fit and window: %+v", q.Visual)
	}
	// With the audio removed an image remains; removing the image too is not allowed.
	_ = c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{AudioFile: ptr("")}})
	if q := cue(c, audio); q.Kind() != show.KindImage || q.AudioFile != nil {
		t.Fatalf("image only: %+v", q)
	}
	if err := c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{ClearVisual: true}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("without media: %v", err)
	}
	if err := c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{ImageDuration: ptr(-1.0)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative duration: %v", err)
	}
	if err := c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{VisualFile: ptr("x.wav")}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-image visual: %v", err)
	}
	for range 3 {
		_ = c.Execute(Undo{})
	}
	if q := cue(c, audio); q.Visual != nil || !q.HasAudioFile() {
		t.Fatalf("undo: %+v", q)
	}
}

func TestVideoOutputCommands(t *testing.T) {
	c, _ := newTestCore(t)
	_ = c.Execute(AddVideoOutput{Name: "Projector"})
	_ = c.Execute(AddVideoOutput{Name: "Ledwall"})
	outs := c.Snapshot().Show.Settings.VideoOutputs
	if len(outs) != 2 || outs[1].Name != "Ledwall" {
		t.Fatalf("windows: %+v", outs)
	}
	id := outs[0].ID
	bg := "/logo.png"
	_ = c.Execute(UpdateVideoOutput{ID: id, Fields: VideoOutputFields{Name: ptr("Stage"), Fit: ptr(show.FitStretch),
		Background: &bg, OpenOnLoad: ptr(false)}})
	o := c.Snapshot().Show.Settings.VideoOutputs[0]
	if o.Name != "Stage" || o.Fit != show.FitStretch || *o.Background != bg || o.OpenOnLoad {
		t.Fatalf("edit: %+v", o)
	}
	if err := c.Execute(UpdateVideoOutput{ID: id, Fields: VideoOutputFields{Fit: ptr("nope")}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fit: %v", err)
	}

	// The window state does not enter the history: undo goes back
	// to the previous edit and the geometry stays.
	_ = c.Execute(SetVideoOutputWindow{ID: id, Geometry: &[4]int{10, 20, 640, 360}, Borderless: ptr(true),
		Screen: &show.Screen{Name: "HDMI", Width: 1920, Height: 1080}})
	if !c.Snapshot().Dirty {
		t.Fatal("the show is marked as modified")
	}
	_ = c.Execute(Undo{})
	o = c.Snapshot().Show.Settings.VideoOutputs[0]
	if o.Name != "Projector" || o.Geometry != [4]int{10, 20, 640, 360} || !o.Borderless || o.Screen.Name != "HDMI" {
		t.Fatalf("window state / undo: %+v", o)
	}
	_ = c.Execute(Redo{})
	_ = c.Execute(SetSceneMode{On: true})
	if err := c.Execute(SetVideoOutputWindow{ID: id, Fullscreen: ptr(true)}); err != nil {
		t.Fatalf("in show mode windows can be arranged: %v", err)
	}
	_ = c.Execute(SetSceneMode{On: false})

	// With the window deleted, the cues that used it go to the first.
	ids := addImages(t, c, 1)
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VisualOutput: &id}})
	_ = c.Execute(RemoveVideoOutput{ID: id})
	s := c.Snapshot().Show
	if len(s.Settings.VideoOutputs) != 1 || s.OutputOf(cue(c, ids[0])).Name != "Ledwall" {
		t.Fatalf("deleted: %+v", s.Settings.VideoOutputs)
	}
	_ = c.Execute(Undo{})
	if s := c.Snapshot().Show; s.OutputOf(cue(c, ids[0])).ID != id || s.Settings.VideoOutputs[0].ID != id {
		t.Fatal("undo of the deletion")
	}
}

func TestRelinkVisual(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addImages(t, c, 1)
	old := cue(c, ids[0]).Visual.File
	_ = os.Remove(old)
	if got := c.MissingFiles(); len(got) != 1 {
		t.Fatalf("missing: %v", got)
	}
	dir := t.TempDir()
	want := writePNG(t, filepath.Join(dir, "sub", filepath.Base(old)))
	if err := c.Execute(RelinkMissing{Folder: dir}); err != nil {
		t.Fatal(err)
	}
	if got := cue(c, ids[0]).Visual.File; got != want {
		t.Fatalf("relinked to %s", got)
	}
	eventually(t, "ready", func() bool { return c.Snapshot().Status[ids[0]] == StatusReady })
}

// Framing and brightness: the cue starts from the window's, everything
// can be undone and reaches the windows (see specs/08-video.md).
func TestFramingAndBrightness(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addImages(t, c, 1)
	out := c.Snapshot().Show.Settings.VideoOutputs[0].ID
	if err := c.Execute(UpdateVideoOutput{ID: out, Fields: VideoOutputFields{FramingY: ptr(-0.1)}}); err != nil {
		t.Fatal(err)
	}
	q := cue(c, ids[0])
	if f := c.Snapshot().Show.FramingOf(q); f != (show.Framing{Y: -0.1, Zoom: 1}) {
		t.Fatalf("from the window: %+v", f)
	}
	// The zoom on the cue starts from the window's framing.
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VisualZoom: ptr(1.5)}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VisualZoom: ptr(1.6)}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{Brightness: ptr(0.5)}}); err != nil {
		t.Fatal(err)
	}
	q = cue(c, ids[0])
	if f := q.Visual.Framing; f == nil || *f != (show.Framing{Y: -0.1, Zoom: 1.6}) || show.BrightnessOf(q) != 0.5 {
		t.Fatalf("cue: %+v %v", f, show.BrightnessOf(q))
	}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VisualZoom: ptr(20.0)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("zoom out of limits: %v", err)
	}
	eventually(t, "ready", func() bool { return c.Snapshot().Status[ids[0]] == StatusReady })
	if err := c.Execute(ToggleCue{ID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	render(eng, 0.1)
	if len(c.Visuals()) != 1 {
		t.Fatal("not on air")
	}
	if v := c.Visuals()[0]; v.Framing != (show.Framing{Y: -0.1, Zoom: 1.6}) || v.Brightness != 0.5 {
		t.Fatalf("state for the windows: %+v", v)
	}
	// Back to the window's; undoing brings back the cue's.
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{ClearFraming: true}}); err != nil {
		t.Fatal(err)
	}
	if v := c.Visuals()[0]; v.Framing != (show.Framing{Y: -0.1, Zoom: 1}) {
		t.Fatalf("the window's: %+v", v.Framing)
	}
	_ = c.Execute(Undo{})
	if f := cue(c, ids[0]).Visual.Framing; f == nil || f.Zoom != 1.6 {
		t.Fatalf("undo: %+v", f)
	}
	_ = c.Execute(Undo{})
	if q := cue(c, ids[0]); show.BrightnessOf(q) != 1 || q.Visual.Framing == nil {
		t.Fatalf("undo the brightness: %v", show.BrightnessOf(q))
	}
	// The two close-together zoom edits are a single step: undoing
	// the cue goes back to having no framing of its own.
	_ = c.Execute(Undo{})
	if q := cue(c, ids[0]); q.Visual.Framing != nil {
		t.Fatalf("undo the zoom: %+v", q.Visual.Framing)
	}
}

// Mirrors: duplicating creates a mirror of the original; a window with
// mirrors does not become a mirror; deleting the original, the mirrors become
// independent with its look, in a single undo step.
func TestMirrorOutputs(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addImages(t, c, 1)
	orig := c.Snapshot().Show.Settings.VideoOutputs[0].ID
	bg := "logo.png"
	if err := c.Execute(UpdateVideoOutput{ID: orig, Fields: VideoOutputFields{Fit: ptr(show.FitCover),
		Background: &bg, FramingZoom: ptr(0.8)}}); err != nil {
		t.Fatal(err)
	}
	_ = c.Execute(AddVideoOutput{Name: "Ledwall"})
	if err := c.Execute(DuplicateVideoOutput{ID: orig}); err != nil {
		t.Fatal(err)
	}
	outs := c.Snapshot().Show.Settings.VideoOutputs
	if len(outs) != 3 || outs[1].Name != "Output 1 (mirror)" || !outs[1].IsMirror() || *outs[1].MirrorOf != orig {
		t.Fatalf("mirror after the original: %+v", outs)
	}
	mirror := outs[1].ID
	// Duplicating the mirror creates another mirror of the original.
	_ = c.Execute(DuplicateVideoOutput{ID: mirror})
	outs = c.Snapshot().Show.Settings.VideoOutputs
	if len(outs) != 4 || *outs[2].MirrorOf != orig || outs[3].Name != "Ledwall" {
		t.Fatalf("mirror of the mirror: %+v", outs)
	}
	if err := c.Execute(UpdateVideoOutput{ID: orig, Fields: VideoOutputFields{MirrorOf: &outs[3].ID}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("window with mirrors: %v", err)
	}
	if err := c.Execute(UpdateVideoOutput{ID: outs[3].ID, Fields: VideoOutputFields{MirrorOf: &mirror}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mirror of a mirror: %v", err)
	}
	// The cue pointing to the mirror goes to the original.
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{VisualOutput: &mirror}})
	if o := c.Snapshot().Show.OutputOf(cue(c, ids[0])); o.ID != orig {
		t.Fatalf("cue on the mirror: %s", o.ID)
	}
	if err := c.Execute(RemoveVideoOutput{ID: orig}); err != nil {
		t.Fatal(err)
	}
	outs = c.Snapshot().Show.Settings.VideoOutputs
	m, _ := c.Snapshot().Show.VideoOutput(mirror)
	if len(outs) != 3 || m.IsMirror() || m.Fit != show.FitCover || m.Background == nil || *m.Background != bg ||
		m.Framing == nil || m.Framing.Zoom != 0.8 {
		t.Fatalf("independent mirror: %+v", m)
	}
	_ = c.Execute(Undo{})
	m, _ = c.Snapshot().Show.VideoOutput(mirror)
	if n := len(c.Snapshot().Show.Settings.VideoOutputs); n != 4 || !m.IsMirror() || m.Background != nil {
		t.Fatalf("undo: %d %+v", n, m)
	}
}

func TestStopAudioAndVisual(t *testing.T) {
	c, eng := newTestCore(t)
	tones := addTones(t, c, 1)
	imgs := addImages(t, c, 1)
	_ = c.Execute(UpdateCues{IDs: append(tones, imgs...), Fields: CueFields{FadeOut: ptr(5.0)}})
	eventually(t, "ready", func() bool {
		s := c.Snapshot()
		return s.Status[tones[0]] == StatusReady && s.Status[imgs[0]] == StatusReady
	})
	_ = c.Execute(ToggleCue{ID: tones[0]})
	_ = c.Execute(ToggleCue{ID: imgs[0]})
	render(eng, 0.05)
	state := func(id string) engine.VoiceState {
		for _, a := range c.Live() {
			if a.CueID == id {
				return a.State
			}
		}
		return 255
	}

	// Stop audio: the track fades with its fade-out, the image stays.
	if err := c.Execute(StopAudio{}); err != nil {
		t.Fatal(err)
	}
	if state(tones[0]) != engine.StateFadingOut || state(imgs[0]) == engine.StateFadingOut {
		t.Fatalf("stop audio: %v %v", state(tones[0]), state(imgs[0]))
	}
	if v := c.Visuals(); len(v) != 1 || v[0].Stopping {
		t.Fatalf("the visual stays on air: %+v", v)
	}

	// Stop visuals: now the image fades.
	if err := c.Execute(StopVisual{}); err != nil {
		t.Fatal(err)
	}
	if state(imgs[0]) != engine.StateFadingOut {
		t.Fatalf("stop visuals: %v", state(imgs[0]))
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "everything stopped", func() bool { return len(c.Snapshot().Active) == 0 })
}
