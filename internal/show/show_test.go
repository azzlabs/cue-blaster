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
	s := New("Prova", "Collezione 1")
	if s.Version != FormatVersion || len(s.Collections) != 1 || s.Collections[0].Name != "Collezione 1" {
		t.Fatalf("show nuovo errato: %+v", s)
	}
	st := s.Settings
	if !st.Outputs.Main.Enabled || st.Outputs.Preview.Enabled || st.LoudnessTargetLUFS != -16 || st.DefaultFadeOut != 2 || st.PanicFade != 1 {
		t.Fatalf("default errati: %+v", st)
	}
	q := s.NewAudioCue("1", "Apertura", "/a/b.wav", DefaultCueDefaults())
	if q.FadeOut != 2 || q.Follow != FollowNone || q.FadeCurve != "equal_power" || *q.AudioFile != "/a/b.wav" {
		t.Fatalf("cue nuova errata: %+v", q)
	}
}

func TestSaveLoadRoundTripWithRelativePaths(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "audio", "apertura.flac")
	outside := filepath.Join(t.TempDir(), "esterno.wav")

	s := New("Spettacolo", "Atto 1")
	c := s.Collections[0]
	q1 := s.NewAudioCue("1", "Apertura", media, DefaultCueDefaults())
	q1.VolumeDB = -3
	lvl := -1.5
	q1.LevelGainDB = &lvl
	q2 := s.NewAudioCue("2", "Esterno", outside, DefaultCueDefaults())
	c.Cues = append(c.Cues, q1, q2)

	path := filepath.Join(dir, "spettacolo"+Extension)
	if err := Save(s, path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("il file temporaneo deve sparire")
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"audio_file": "audio/apertura.flac"`) {
		t.Fatalf("il media nella cartella dello show va salvato relativo:\n%s", raw)
	}
	if *q1.AudioFile != media {
		t.Fatal("Save non deve modificare lo show in memoria")
	}

	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	g1 := got.Collections[0].Cues[0]
	if ResolvePath(dir, *g1.AudioFile) != media {
		t.Fatalf("percorso risolto %q, voglio %q", ResolvePath(dir, *g1.AudioFile), media)
	}
	if ResolvePath(dir, *got.Collections[0].Cues[1].AudioFile) != outside {
		t.Fatal("il media fuori dalla cartella resta assoluto")
	}
	if g1.GainDB() != -4.5 || g1.Name != "Apertura" || got.Name != "Spettacolo" {
		t.Fatalf("dati persi: %+v", g1)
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
		t.Fatalf("dopo il salva con nome il media punta a %q, voglio %q", p, media)
	}
}

func TestLoadRejectsNewerVersion(t *testing.T) {
	_, err := Parse([]byte(`{"version": 99, "name": "futuro"}`))
	if !errors.Is(err, ErrTooNew) {
		t.Fatalf("errore %v, voglio ErrTooNew", err)
	}
	if _, err := Parse([]byte(`non json`)); err == nil {
		t.Fatal("JSON non valido deve dare errore")
	}
}

func TestLoadNormalizesMissingFields(t *testing.T) {
	s, err := Parse([]byte(`{"version":1,"name":"x","collections":[{"name":"c","cues":[{"name":"q","audio_file":"a.wav"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	q := s.Collections[0].Cues[0]
	if q.ID == "" || s.Collections[0].ID == "" || q.Follow != FollowNone || s.Settings.VideoOutputs == nil {
		t.Fatalf("campi non normalizzati: %+v", q)
	}
}

func TestNextNumberAndDuration(t *testing.T) {
	s := New("S", "C")
	c := s.Collections[0]
	if c.NextNumber() != "1" {
		t.Fatal("prima cue: 1")
	}
	for _, n := range []string{"1", "2.5", "A3", "7"} {
		q := s.NewAudioCue(n, n, "x.wav", DefaultCueDefaults())
		c.Cues = append(c.Cues, q)
	}
	if c.NextNumber() != "8" {
		t.Fatalf("NextNumber = %s, voglio 8", c.NextNumber())
	}

	q := c.Cues[0]
	if _, ok := q.Duration(); ok {
		t.Fatal("senza analisi la durata non è nota")
	}
	q.Analysis = &Analysis{Duration: 100}
	q.Start = 10
	end := 40.0
	q.End = &end
	if d, _ := q.Duration(); d != 30 {
		t.Fatalf("durata tagliata %v, voglio 30", d)
	}
}

func TestStorePath(t *testing.T) {
	dir := filepath.Join(string(filepath.Separator), "show")
	if got := StorePath(dir, filepath.Join(dir, "a", "b.wav")); got != "a/b.wav" {
		t.Fatalf("StorePath = %q", got)
	}
	if got := StorePath("", filepath.Join(dir, "b.wav")); got != filepath.ToSlash(filepath.Join(dir, "b.wav")) {
		t.Fatalf("senza cartella dello show resta assoluto: %q", got)
	}
	if NameFromPath("/x/Brano finale.mp3") != "Brano finale" {
		t.Fatal("NameFromPath")
	}
}

func TestFraming(t *testing.T) {
	x, y, w, h := Framing{X: 0.1, Y: -0.2, Zoom: 0.5}.Rect()
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(x, 0.35) || !near(y, 0.05) || w != 0.5 || h != 0.5 {
		t.Fatalf("rettangolo: %v %v %v %v", x, y, w, h)
	}
	if c := (Framing{X: 3, Y: -3, Zoom: 50}).Clamp(); c != (Framing{X: 1, Y: -1, Zoom: MaxZoom}) {
		t.Fatalf("limiti: %+v", c)
	}
	// From a file: missing zoom = 100 %, brightness within limits.
	s, err := Parse([]byte(`{"version":1,"settings":{"video_outputs":[{"id":"o","name":"P","framing":{"x":0.1}}]},
		"collections":[{"id":"c","name":"C","cues":[{"id":"q","name":"Q","visual":{"kind":"image","file":"a.png","brightness":2}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	q := s.Collections[0].Cues[0]
	if f := s.FramingOf(q); f != (Framing{X: 0.1, Zoom: 1}) {
		t.Fatalf("inquadratura della finestra: %+v", f)
	}
	if BrightnessOf(q) != 1 {
		t.Fatalf("luminosità: %v", BrightnessOf(q))
	}
	q.Visual.Framing = &Framing{Zoom: 2}
	if f := s.FramingOf(q); f != (Framing{Zoom: 2}) {
		t.Fatalf("inquadratura della cue: %+v", f)
	}
}

func TestMirrors(t *testing.T) {
	s, err := Parse([]byte(`{"version":1,"settings":{"video_outputs":[
		{"id":"m","name":"Specchio","mirror_of":"p"},
		{"id":"p","name":"Proiettore","fit":"cover"},
		{"id":"x","name":"Catena","mirror_of":"m"},
		{"id":"y","name":"Orfano","mirror_of":"manca"}]},
		"collections":[{"id":"c","name":"C","cues":[
			{"id":"q","name":"Q","visual":{"kind":"image","file":"a.png","output":"m"}},
			{"id":"r","name":"R","visual":{"kind":"image","file":"b.png"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	outs := s.Settings.VideoOutputs
	if !outs[0].IsMirror() || outs[2].IsMirror() || outs[3].IsMirror() {
		t.Fatalf("catene e orfani tolti: %+v", outs)
	}
	q, r := s.Collections[0].Cues[0], s.Collections[0].Cues[1]
	// A cue on a mirror goes to the original; without a window, to the first
	// one that is not a mirror.
	if s.OutputOf(q).ID != "p" || s.OutputOf(r).ID != "p" || s.FitOf(q) != FitCover {
		t.Fatalf("finestra: %s %s %s", s.OutputOf(q).ID, s.OutputOf(r).ID, s.FitOf(q))
	}
	if m := s.MirrorsOf("p"); len(m) != 1 || m[0] != "m" {
		t.Fatalf("specchi: %v", m)
	}
}

func TestSlideshow(t *testing.T) {
	// Natural order, case-insensitive.
	names := []string{"img10.png", "IMG2.png", "img1.png", "b.png", "a01.png", "a1.png"}
	slices.SortFunc(names, naturalCompare)
	if want := []string{"a01.png", "a1.png", "b.png", "img1.png", "IMG2.png", "img10.png"}; !slices.Equal(names, want) {
		t.Fatalf("ordine: %v", names)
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
		t.Fatalf("limiti: %v %v %v", d, xf, loop)
	}

	// Round-trip with the folder relative to the show.
	dir := t.TempDir()
	s := New("S", "C")
	q := s.NewSlideshowCue("1", "Foto", filepath.Join(dir, "foto"), CueDefaults{})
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
	if g.Kind() != KindSlideshow || g.Visual.File != "foto" ||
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
		{MIDIOut{Type: MIDIOutNoteOn, Channel: 1, Number: 60, Value: 127}, "90 3c 7f", "Nota 60 (C3) · vel. 127 · can. 1"},
		{MIDIOut{Type: MIDIOutNoteOff, Channel: 16, Number: 61, Value: 0}, "8f 3d 00", "Note Off 61 (C#3) · can. 16"},
		{MIDIOut{Type: MIDIOutCC, Channel: 2, Number: 7, Value: 100}, "b1 07 64", "CC 7 = 100 · can. 2"},
		{MIDIOut{Type: MIDIOutProgram, Channel: 1, Number: 5, Value: 99}, "c0 05", "PC 5 · can. 1"},
	} {
		if got := fmt.Sprintf("% x", c.m.Bytes()); got != c.bytes {
			t.Errorf("%+v: byte % s", c.m, got)
		}
		if got := c.m.Describe(); got != c.desc {
			t.Errorf("%+v: %q", c.m, got)
		}
	}
	if off := (MIDIOut{Type: MIDIOutNoteOn, Channel: 3, Number: 64, Value: 90}).NoteOff(); fmt.Sprintf("% x", off) != "82 40 00" {
		t.Fatalf("Note Off: % x", off)
	}
	if (MIDIOut{Type: MIDIOutCC}).NoteOff() != nil {
		t.Fatal("Note Off solo per le note")
	}

	// Round-trip, with out-of-range values brought back inside.
	dir := t.TempDir()
	s := New("S", "C")
	q := s.NewMIDICue("1", "Scena", CueDefaults{})
	d := 0.5
	q.MIDIOut.NoteOffAfter = &d
	bad := s.NewMIDICue("2", "Fuori", CueDefaults{})
	*bad.MIDIOut = MIDIOut{Type: "boh", Channel: 40, Number: 300, Value: -3, NoteOffAfter: &d}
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
		t.Fatalf("limiti: %+v", b.MIDIOut)
	}
}
