package show

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNewDefaults(t *testing.T) {
	s := New("Test", "Collection 1")
	if s.Version != FormatVersion || len(s.Collections) != 1 || s.Collections[0].Name != "Collection 1" {
		t.Fatalf("wrong new show: %+v", s)
	}
	st := s.Settings
	if !st.Outputs.Main.Enabled || st.Outputs.Preview.Enabled || st.LoudnessTargetLUFS != -16 || st.DefaultFadeOut != 2 || st.PanicFade != 1 {
		t.Fatalf("wrong defaults: %+v", st)
	}
	q := s.NewAudioCue("1", "Opening", "/a/b.wav", DefaultCueDefaults())
	if q.FadeOut != 2 || q.Follow != FollowNone || q.FadeCurve != "equal_power" || *q.AudioFile != "/a/b.wav" {
		t.Fatalf("wrong new cue: %+v", q)
	}
}

func TestSaveLoadRoundTripWithRelativePaths(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "audio", "opening.flac")
	outside := filepath.Join(t.TempDir(), "outside.wav")

	s := New("Show", "Act 1")
	c := s.Collections[0]
	q1 := s.NewAudioCue("1", "Opening", media, DefaultCueDefaults())
	q1.VolumeDB = -3
	lvl := -1.5
	q1.LevelGainDB = &lvl
	q2 := s.NewAudioCue("2", "Outside", outside, DefaultCueDefaults())
	c.Cues = append(c.Cues, q1, q2)

	path := filepath.Join(dir, "show"+Extension)
	if err := Save(s, path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("the temporary file must disappear")
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"audio_file": "audio/opening.flac"`) {
		t.Fatalf("media inside the show folder must be saved as relative:\n%s", raw)
	}
	if *q1.AudioFile != media {
		t.Fatal("Save must not change the show in memory")
	}

	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	g1 := got.Collections[0].Cues[0]
	if ResolvePath(dir, *g1.AudioFile) != media {
		t.Fatalf("resolved path %q, want %q", ResolvePath(dir, *g1.AudioFile), media)
	}
	if ResolvePath(dir, *got.Collections[0].Cues[1].AudioFile) != outside {
		t.Fatal("media outside the folder stays absolute")
	}
	if g1.GainDB() != -4.5 || g1.Name != "Opening" || got.Name != "Show" {
		t.Fatalf("data lost: %+v", g1)
	}
}

func TestSaveAsMovesRelativePaths(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	media := filepath.Join(oldDir, "a.wav")
	s := New("S", "C")
	s.Collections[0].Cues = append(s.Collections[0].Cues, s.NewAudioCue("1", "A", "a.wav", DefaultCueDefaults())) // relative to oldDir
	s.MakeAbsolute(oldDir)
	if err := Save(s, filepath.Join(newDir, "s"+Extension)); err != nil {
		t.Fatal(err)
	}
	got, _ := Load(filepath.Join(newDir, "s"+Extension))
	if p := ResolvePath(newDir, *got.Collections[0].Cues[0].AudioFile); p != media {
		t.Fatalf("after save as the media points to %q, want %q", p, media)
	}
}

func TestLoadRejectsNewerVersion(t *testing.T) {
	_, err := Parse([]byte(`{"version": 99, "name": "future"}`))
	if !errors.Is(err, ErrTooNew) {
		t.Fatalf("error %v, want ErrTooNew", err)
	}
	if _, err := Parse([]byte(`non json`)); err == nil {
		t.Fatal("invalid JSON must give an error")
	}
}

func TestLoadNormalizesMissingFields(t *testing.T) {
	s, err := Parse([]byte(`{"version":1,"name":"x","collections":[{"name":"c","cues":[{"name":"q","audio_file":"a.wav"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	q := s.Collections[0].Cues[0]
	if q.ID == "" || s.Collections[0].ID == "" || q.Follow != FollowNone || s.Settings.VideoOutputs == nil {
		t.Fatalf("fields not normalized: %+v", q)
	}
}

func TestNextNumberAndDuration(t *testing.T) {
	s := New("S", "C")
	c := s.Collections[0]
	if c.NextNumber() != "1" {
		t.Fatal("first cue: 1")
	}
	for _, n := range []string{"1", "2.5", "A3", "7"} {
		q := s.NewAudioCue(n, n, "x.wav", DefaultCueDefaults())
		c.Cues = append(c.Cues, q)
	}
	if c.NextNumber() != "8" {
		t.Fatalf("NextNumber = %s, want 8", c.NextNumber())
	}

	q := c.Cues[0]
	if _, ok := q.Duration(); ok {
		t.Fatal("without analysis the duration is unknown")
	}
	q.Analysis = &Analysis{Duration: 100}
	q.Start = 10
	end := 40.0
	q.End = &end
	if d, _ := q.Duration(); d != 30 {
		t.Fatalf("trimmed duration %v, want 30", d)
	}
}

func TestStorePath(t *testing.T) {
	dir := filepath.Join(string(filepath.Separator), "show")
	if got := StorePath(dir, filepath.Join(dir, "a", "b.wav")); got != "a/b.wav" {
		t.Fatalf("StorePath = %q", got)
	}
	if got := StorePath("", filepath.Join(dir, "b.wav")); got != filepath.ToSlash(filepath.Join(dir, "b.wav")) {
		t.Fatalf("without a show folder it stays absolute: %q", got)
	}
	if NameFromPath("/x/Final track.mp3") != "Final track" {
		t.Fatal("NameFromPath")
	}
}

func TestFraming(t *testing.T) {
	x, y, w, h := Framing{X: 0.1, Y: -0.2, Zoom: 0.5}.Rect()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(x, 0.35) || !near(y, 0.05) || w != 0.5 || h != 0.5 {
		t.Fatalf("rectangle: %v %v %v %v", x, y, w, h)
	}
	if c := (Framing{X: 3, Y: -3, Zoom: 50}).Clamp(); c != (Framing{X: 1, Y: -1, Zoom: MaxZoom}) {
		t.Fatalf("limits: %+v", c)
	}
	// From a file: missing zoom = 100 %, brightness within limits.
	s, err := Parse([]byte(`{"version":1,"settings":{"video_outputs":[{"id":"o","name":"P","framing":{"x":0.1}}]},
		"collections":[{"id":"c","name":"C","cues":[{"id":"q","name":"Q","visual":{"kind":"image","file":"a.png","brightness":2}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	q := s.Collections[0].Cues[0]
	if f := s.FramingOf(q); f != (Framing{X: 0.1, Zoom: 1}) {
		t.Fatalf("window framing: %+v", f)
	}
	if BrightnessOf(q) != 1 {
		t.Fatalf("brightness: %v", BrightnessOf(q))
	}
	q.Visual.Framing = &Framing{Zoom: 2}
	if f := s.FramingOf(q); f != (Framing{Zoom: 2}) {
		t.Fatalf("cue framing: %+v", f)
	}
}

func TestMirrors(t *testing.T) {
	s, err := Parse([]byte(`{"version":1,"settings":{"video_outputs":[
		{"id":"m","name":"Mirror","mirror_of":"p"},
		{"id":"p","name":"Projector","fit":"cover"},
		{"id":"x","name":"Catena","mirror_of":"m"},
		{"id":"y","name":"Orphan","mirror_of":"missing"}]},
		"collections":[{"id":"c","name":"C","cues":[
			{"id":"q","name":"Q","visual":{"kind":"image","file":"a.png","output":"m"}},
			{"id":"r","name":"R","visual":{"kind":"image","file":"b.png"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	outs := s.Settings.VideoOutputs
	if !outs[0].IsMirror() || outs[2].IsMirror() || outs[3].IsMirror() {
		t.Fatalf("chains and orphans removed: %+v", outs)
	}
	q, r := s.Collections[0].Cues[0], s.Collections[0].Cues[1]
	// A cue on a mirror goes to the original; without a window, to the first
	// one that is not a mirror.
	if s.OutputOf(q).ID != "p" || s.OutputOf(r).ID != "p" || s.FitOf(q) != FitCover {
		t.Fatalf("window: %s %s %s", s.OutputOf(q).ID, s.OutputOf(r).ID, s.FitOf(q))
	}
	if m := s.MirrorsOf("p"); len(m) != 1 || m[0] != "m" {
		t.Fatalf("mirrors: %v", m)
	}
}

func TestSlideshow(t *testing.T) {
	// Natural order, case-insensitive.
	names := []string{"img10.png", "IMG2.png", "img1.png", "b.png", "a01.png", "a1.png"}
	slices.SortFunc(names, naturalCompare)
	if want := []string{"a01.png", "a1.png", "b.png", "img1.png", "IMG2.png", "img10.png"}; !slices.Equal(names, want) {
		t.Fatalf("order: %v", names)
	}

	// Current image, next one and crossfade from the position.
	for _, c := range []struct {
		pos     float64
		n       int
		loop    bool
		cur, nx int
		x       float64
	}{
		{0, 3, true, 0, 1, 0},
		{4.5, 3, true, 0, 1, 0.5},  // halfway through the crossfade (5 s, 1 s)
		{5, 3, true, 1, 2, 0},      // change done
		{14.5, 3, true, 2, 0, 0.5}, // from the last to the first
		{15.2, 3, true, 0, 1, 0},
		{14.5, 3, false, 2, -1, 0}, // without loop the last one stays
		{99, 3, false, 2, -1, 0},
		{4.5, 1, true, 0, -1, 0}, // a single image: no crossfades
	} {
		cur, nx, x := SlideAt(c.pos, c.n, 5, 1, c.loop)
		if cur != c.cur || nx != c.nx || math.Abs(x-c.x) > 1e-9 {
			t.Errorf("SlideAt(%v, %d, loop %v) = %d %d %v", c.pos, c.n, c.loop, cur, nx, x)
		}
	}

	// Timing defaults and limits.
	v := &Visual{Kind: VisualSlideshow}
	if d, xf, loop := v.SlideTiming(); d != 5 || xf != 1 || !loop {
		t.Fatalf("default: %v %v %v", d, xf, loop)
	}
	d, x, no := 0.2, 3.0, false
	v.SlideDuration, v.SlideCrossfade, v.SlideLoop = &d, &x, &no
	if d, xf, loop := v.SlideTiming(); d != MinSlideDuration || xf != MinSlideDuration/2 || loop {
		t.Fatalf("limits: %v %v %v", d, xf, loop)
	}

	// Round-trip with the folder relative to the show.
	dir := t.TempDir()
	s := New("S", "C")
	q := s.NewSlideshowCue("1", "Photos", filepath.Join(dir, "photos"), CueDefaults{})
	q.Visual.SlideDuration, q.Visual.SlideLoop = &d, &no
	s.Collections[0].Cues = append(s.Collections[0].Cues, q)
	path := filepath.Join(dir, "s"+Extension)
	if err := Save(s, path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	g := got.Collections[0].Cues[0]
	if g.Kind() != KindSlideshow || g.Visual.File != "photos" ||
		*g.Visual.SlideDuration != d || *g.Visual.SlideLoop || g.Visual.SlideCrossfade != nil {
		t.Fatalf("round-trip: %+v", g.Visual)
	}
}

func TestMIDIOut(t *testing.T) {
	for _, c := range []struct {
		m     MIDIOut
		bytes string
		desc  string
	}{
		{MIDIOut{Type: MIDIOutNoteOn, Channel: 1, Number: 60, Value: 127}, "90 3c 7f", "Note 60 (C3) · vel. 127 · ch. 1"},
		{MIDIOut{Type: MIDIOutNoteOff, Channel: 16, Number: 61, Value: 0}, "8f 3d 00", "Note Off 61 (C#3) · ch. 16"},
		{MIDIOut{Type: MIDIOutCC, Channel: 2, Number: 7, Value: 100}, "b1 07 64", "CC 7 = 100 · ch. 2"},
		{MIDIOut{Type: MIDIOutProgram, Channel: 1, Number: 5, Value: 99}, "c0 05", "PC 5 · ch. 1"},
	} {
		if got := fmt.Sprintf("% x", c.m.Bytes()); got != c.bytes {
			t.Errorf("%+v: bytes % s", c.m, got)
		}
		if got := c.m.Describe(); got != c.desc {
			t.Errorf("%+v: %q", c.m, got)
		}
	}
	if off := (MIDIOut{Type: MIDIOutNoteOn, Channel: 3, Number: 64, Value: 90}).NoteOff(); fmt.Sprintf("% x", off) != "82 40 00" {
		t.Fatalf("Note Off: % x", off)
	}
	if (MIDIOut{Type: MIDIOutCC}).NoteOff() != nil {
		t.Fatal("Note Off only for notes")
	}

	// Round-trip, with out-of-range values brought back inside.
	dir := t.TempDir()
	s := New("S", "C")
	q := s.NewMIDICue("1", "Scena", CueDefaults{})
	d := 0.5
	q.MIDIOut.NoteOffAfter = &d
	bad := s.NewMIDICue("2", "Out of range", CueDefaults{})
	*bad.MIDIOut = MIDIOut{Type: "nope", Channel: 40, Number: 300, Value: -3, NoteOffAfter: &d}
	s.Collections[0].Cues = append(s.Collections[0].Cues, q, bad)
	path := filepath.Join(dir, "s"+Extension)
	if err := Save(s, path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	g, b := got.Collections[0].Cues[0], got.Collections[0].Cues[1]
	if g.Kind() != KindMIDI || *g.MIDIOut.NoteOffAfter != 0.5 || g.MIDIOut.Number != 60 {
		t.Fatalf("round-trip: %+v", g.MIDIOut)
	}
	if b.MIDIOut.Type != MIDIOutNoteOn || b.MIDIOut.Channel != 16 || b.MIDIOut.Number != 127 || b.MIDIOut.Value != 0 {
		t.Fatalf("limits: %+v", b.MIDIOut)
	}
}
