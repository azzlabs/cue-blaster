package engine

import (
	"io"
	"math"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// Engine tests run at 1000 Hz: 1 frame = 1 ms, so durations in
// seconds read directly as frames (0.1 s = 100 frames).
const testRate = 1000

// memSource is a synthetic source: frame i is val(i) on both channels.
type memSource struct {
	n   int64
	pos int64
	val func(i int64) float32
}

func (m *memSource) Read(dst []float32) (int, error) {
	frames := min(int64(len(dst)/Channels), m.n-m.pos)
	for i := range frames {
		v := m.val(m.pos + i)
		dst[2*i], dst[2*i+1] = v, v
	}
	m.pos += frames
	if m.pos >= m.n {
		return int(frames), io.EOF
	}
	return int(frames), nil
}
func (m *memSource) SeekFrame(f int64) error { m.pos = min(max(f, 0), m.n); return nil }
func (m *memSource) Len() int64              { return m.n }
func (m *memSource) Close() error            { return nil }
func (m *memSource) Info() decode.Info {
	return decode.Info{Format: "mem", SampleRate: testRate, Channels: 2, Frames: m.n}
}

func constant(v float32) func(int64) float32 { return func(int64) float32 { return v } }
func index(i int64) float32                  { return float32(i) }

func opener(n int64, val func(int64) float32) SourceOpener {
	return func() (decode.Source, error) { return &memSource{n: n, val: val}, nil }
}

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	e := New(testRate)
	t.Cleanup(e.Close)
	return e
}

func prepare(t *testing.T, e *Engine, n int64, val func(int64) float32, start, end int64) *Clip {
	t.Helper()
	c, err := e.PrepareSource(opener(n, val), start, end)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func start(t *testing.T, e *Engine, c *Clip, p VoiceParams) VoiceID {
	t.Helper()
	id, err := e.Start(c, p)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// render renders frames frames in blocks of 64 and returns the left channel.
func render(e *Engine, frames int) []float32 {
	out := make([]float32, 0, frames)
	buf := make([]float32, 64*Channels)
	for len(out) < frames {
		n := min(64, frames-len(out))
		e.Render(buf[:n*Channels])
		for i := range n {
			out = append(out, buf[2*i])
		}
	}
	return out
}

// waitData waits until a voice has at least frames frames ready (remaining
// preroll + ring) or reading has finished: it simulates a fast disk.
func waitData(e *Engine, id VoiceID, frames int) {
	e.mu.Lock()
	v := e.reg[id]
	e.mu.Unlock()
	if v == nil {
		return
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		pre := max(len(v.clip.preroll)-v.preIdx, 0)
		if pre+v.stream.ring.available() >= frames*Channels || v.stream.eof.Load() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// renderFed renders frames frames waiting for data before each block.
func renderFed(e *Engine, id VoiceID, frames int) []float32 {
	out := make([]float32, 0, frames)
	for len(out) < frames {
		n := min(64, frames-len(out))
		waitData(e, id, n)
		out = append(out, render(e, n)...)
	}
	return out
}

func waitEvent(t *testing.T, e *Engine, kind EventKind, id VoiceID) Event {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case ev := <-e.Events():
			if ev.Kind == kind && ev.Voice == id {
				return ev
			}
		case <-timeout:
			t.Fatalf("evento %v per la voce %d non arrivato", kind, id)
		}
	}
}

func near(a, b float32, tol float64) bool { return math.Abs(float64(a-b)) <= tol }

func TestPlaysWholeClipAndEnds(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 500, constant(0.5), 0, -1), VoiceParams{})
	out := render(e, 600)
	for i := range 500 {
		if out[i] != 0.5 {
			t.Fatalf("frame %d = %v, voglio 0.5", i, out[i])
		}
	}
	for i := 500; i < 600; i++ {
		if out[i] != 0 {
			t.Fatalf("dopo la fine frame %d = %v", i, out[i])
		}
	}
	waitEvent(t, e, EventStarted, id)
	if ev := waitEvent(t, e, EventEnded, id); ev.Reason != EndNatural {
		t.Fatalf("motivo %v, voglio fine naturale", ev.Reason)
	}
}

func TestStartEndPoints(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 1000, index, 100, 300), VoiceParams{})
	out := render(e, 250)
	for i := range 200 {
		if out[i] != float32(100+i) {
			t.Fatalf("frame %d = %v, voglio %d", i, out[i], 100+i)
		}
	}
	if out[200] != 0 {
		t.Fatal("la voce deve fermarsi al punto di fine")
	}
	waitEvent(t, e, EventEnded, id)
}

func TestVoicesAreSummedWithGain(t *testing.T) {
	e := newTestEngine(t)
	start(t, e, prepare(t, e, 200, constant(0.25), 0, -1), VoiceParams{})
	start(t, e, prepare(t, e, 200, constant(0.5), 0, -1), VoiceParams{GainDB: -6.0206})
	out := render(e, 10)
	if !near(out[5], 0.5, 1e-4) { // 0.25 + 0.5·0.5
		t.Fatalf("somma = %v, voglio 0.5", out[5])
	}
}

func TestFadeInFollowsCurve(t *testing.T) {
	for _, curve := range []dsp.Curve{dsp.CurveLinear, dsp.CurveEqualPower, dsp.CurveExponential} {
		e := newTestEngine(t)
		start(t, e, prepare(t, e, 500, constant(1), 0, -1), VoiceParams{FadeIn: 0.1, Curve: curve})
		out := render(e, 150)
		for i := range 100 {
			want := float32(curve.Shape(float64(i) / 100))
			if !near(out[i], want, 1e-5) {
				t.Fatalf("%s frame %d = %v, voglio %v", curve, i, out[i], want)
			}
		}
		if out[120] != 1 {
			t.Fatalf("%s: dopo il fade-in il guadagno deve essere 1, ho %v", curve, out[120])
		}
	}
}

func TestStopDuringFadeInHasNoJump(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 2000, constant(1), 0, -1), VoiceParams{FadeIn: 0.1, Curve: dsp.CurveLinear})
	before := render(e, 50) // halfway through the fade-in: 0.5
	e.Stop(id, 0.1)         // 100 frames from 1 to 0 → from 0.5, 50 are enough
	after := render(e, 80)
	if math.Abs(float64(after[0]-before[49])) > 0.02 {
		t.Fatalf("salto allo stop: %v → %v", before[49], after[0])
	}
	for i := 1; i < 50; i++ {
		if after[i] > after[i-1] {
			t.Fatalf("il fade-out deve scendere: frame %d", i)
		}
	}
	if after[55] != 0 {
		t.Fatalf("dopo ~50 frame la voce deve essere muta, ho %v", after[55])
	}
	if ev := waitEvent(t, e, EventEnded, id); ev.Reason != EndStopped {
		t.Fatalf("motivo %v", ev.Reason)
	}
}

func TestSecondStopKeepsFasterFade(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 5000, constant(1), 0, -1), VoiceParams{Curve: dsp.CurveLinear})
	render(e, 10)
	e.Stop(id, 0.1) // fast
	render(e, 10)
	e.Stop(id, 1.0) // slower: must be ignored
	out := render(e, 200)
	if out[100] != 0 {
		t.Fatal("il secondo stop più lento non deve allungare la dissolvenza")
	}
}

func TestCut(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 5000, constant(1), 0, -1), VoiceParams{FadeOut: 2})
	render(e, 10)
	e.Cut(id)
	out := render(e, 20)
	if out[0] >= 1 || out[0] < 0.7 {
		t.Fatalf("lo stop secco parte con una micro-rampa, primo frame %v", out[0])
	}
	if out[10] != 0 {
		t.Fatalf("dopo 5 ms la voce deve essere muta, ho %v", out[10])
	}
	if ev := waitEvent(t, e, EventEnded, id); ev.Reason != EndCut {
		t.Fatalf("motivo %v", ev.Reason)
	}
}

func TestStopUsesVoiceFadeOut(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 5000, constant(1), 0, -1), VoiceParams{FadeOut: 0.2, Curve: dsp.CurveLinear})
	render(e, 10)
	e.Stop(id, -1)
	out := render(e, 250)
	if !near(out[100], 0.5, 0.02) || out[210] != 0 {
		t.Fatalf("fade-out di 200 frame: a metà %v, dopo %v", out[100], out[210])
	}
	waitEvent(t, e, EventEnded, id)
}

func TestFadeOutAtEnd(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 1000, constant(1), 0, -1),
		VoiceParams{FadeOut: 0.2, FadeOutAtEnd: true, Curve: dsp.CurveLinear})
	out := render(e, 1100)
	if out[799] != 1 {
		t.Fatalf("prima del fade a fine cue il guadagno è 1, ho %v", out[799])
	}
	if !near(out[900], 0.5, 0.02) {
		t.Fatalf("a metà del fade a fine cue %v, voglio 0.5", out[900])
	}
	if out[1000] != 0 {
		t.Fatal("la voce deve finire sul punto di fine")
	}
	if ev := waitEvent(t, e, EventEnded, id); ev.Reason != EndNatural {
		t.Fatalf("il fade a fine cue è una fine naturale, ho %v", ev.Reason)
	}
}

func TestFadesScaledOnShortCue(t *testing.T) {
	e := newTestEngine(t)
	start(t, e, prepare(t, e, 100, constant(1), 0, -1),
		VoiceParams{FadeIn: 0.1, FadeOut: 0.1, FadeOutAtEnd: true, Curve: dsp.CurveLinear})
	out := render(e, 110)
	// 100 frames, fades of 100+100 → scaled to 50+50: peak halfway.
	if !near(out[49], 0.98, 0.03) || !near(out[25], 0.5, 0.03) || !near(out[75], 0.5, 0.03) {
		t.Fatalf("fade scalati errati: %v %v %v", out[25], out[49], out[75])
	}
}

func TestLoopAndUnloop(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 1000, index, 100, 400), VoiceParams{Loop: true}) // 300 frames
	out := renderFed(e, id, 1000)
	for i := range 1000 {
		if want := float32(100 + i%300); out[i] != want {
			t.Fatalf("loop frame %d = %v, voglio %v", i, out[i], want)
		}
	}
	e.SetLoop(id, false)
	render(e, 400) // ends within the current pass
	if ev := waitEvent(t, e, EventEnded, id); ev.Reason != EndNatural {
		t.Fatalf("motivo %v", ev.Reason)
	}
}

func TestMarks(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 1000, constant(1), 0, -1), VoiceParams{Marks: []float64{0.3, 0.1}})
	render(e, 50)
	select {
	case ev := <-e.Events():
		if ev.Kind == EventMark {
			t.Fatal("marcatore emesso troppo presto")
		}
	case <-time.After(50 * time.Millisecond):
	}
	render(e, 100)
	if ev := waitEvent(t, e, EventMark, id); ev.Mark != 0 {
		t.Fatalf("primo marcatore (0,1 s) atteso, ho indice %d", ev.Mark)
	}
	render(e, 200)
	if ev := waitEvent(t, e, EventMark, id); ev.Mark != 1 {
		t.Fatalf("secondo marcatore atteso, ho indice %d", ev.Mark)
	}
}

func TestPauseResume(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 2000, index, 0, -1), VoiceParams{})
	render(e, 100)
	e.Pause(id)
	out := render(e, 100)
	if out[0] == 0 || out[50] != 0 {
		t.Fatalf("la pausa scende in 20 ms e poi resta muta: %v, %v", out[0], out[50])
	}
	posPaused := e.Voices()[0].Position
	render(e, 100)
	if e.Voices()[0].Position != posPaused || e.Voices()[0].State != StatePaused {
		t.Fatal("in pausa la posizione non deve avanzare")
	}
	e.Resume(id)
	out = render(e, 100)
	// Resumes from where it stopped (≈ frame 120), with a micro-ramp.
	if out[50] < 160 || out[50] > 180 {
		t.Fatalf("dopo la ripresa frame 50 = %v, atteso ~170", out[50])
	}
}

func TestSeek(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 2500, index, 0, -1), VoiceParams{})
	render(e, 50)
	if err := e.Seek(id, 1.5); err != nil {
		t.Fatal(err)
	}
	out := render(e, 50)
	// After the 5 ms out and 5 ms in micro-ramp: values from 1500.
	if !near(out[20], float32(1500+20-5), 2) {
		t.Fatalf("dopo il seek frame 20 = %v, atteso ~1515", out[20])
	}
	if p := e.Voices()[0].Position; p < 1.5 || p > 1.6 {
		t.Fatalf("posizione dopo il seek %v", p)
	}
}

// A jump that arrives during the pause ramp does not cancel it: the voice
// stays paused at the new point and restarts from there.
func TestSeekDuringPauseRamp(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 2500, index, 0, -1), VoiceParams{})
	render(e, 50)
	e.Pause(id)
	if err := e.Seek(id, 1.5); err != nil {
		t.Fatal(err)
	}
	render(e, 100)
	v := e.Voices()[0]
	if v.State != StatePaused || v.Position < 1.5 || v.Position > 1.51 {
		t.Fatalf("in pausa sul nuovo punto: %+v", v)
	}
	e.Resume(id)
	out := render(e, 50)
	if !near(out[30], 1530, 3) {
		t.Fatalf("ripresa dal nuovo punto: frame 30 = %v", out[30])
	}
}

func TestSetGainRamps(t *testing.T) {
	e := newTestEngine(t)
	id := start(t, e, prepare(t, e, 1000, constant(1), 0, -1), VoiceParams{})
	render(e, 10)
	e.SetGain(id, dsp.MinDB)
	out := render(e, 60)
	if out[0] >= 1 || out[0] < 0.9 || out[55] != 0 {
		t.Fatalf("cambio di volume con rampa di 50 ms: %v … %v", out[0], out[55])
	}
}

func TestStreamingBeyondPreroll(t *testing.T) {
	e := newTestEngine(t)
	e.SetPreroll(0.1)
	const n = 12000 // 12 s: more than the preroll (0.1 s) and the ring (4 s)
	id := start(t, e, prepare(t, e, n, index, 0, -1), VoiceParams{})
	e.mu.Lock()
	v := e.reg[id]
	e.mu.Unlock()
	out := renderFed(e, id, n)
	for i, x := range out {
		if x != float32(i) {
			t.Fatalf("frame %d = %v: dati persi o duplicati", i, x)
		}
	}
	render(e, 64)
	waitEvent(t, e, EventEnded, id)
	if u := v.underrunPub.Load(); u != 0 {
		t.Fatalf("underrun: %d", u)
	}
}

func TestTooManyVoices(t *testing.T) {
	e := newTestEngine(t)
	c := prepare(t, e, 1000, constant(0), 0, -1)
	var last VoiceID
	for range MaxVoices + 1 {
		last = start(t, e, c, VoiceParams{})
	}
	render(e, 1)
	if ev := waitEvent(t, e, EventEnded, last); ev.Reason != EndRejected {
		t.Fatalf("la voce oltre il limite va rifiutata, motivo %v", ev.Reason)
	}
}

func TestStopAllAndCutAll(t *testing.T) {
	e := newTestEngine(t)
	a := start(t, e, prepare(t, e, 5000, constant(0.5), 0, -1), VoiceParams{})
	b := start(t, e, prepare(t, e, 5000, constant(0.5), 0, -1), VoiceParams{})
	render(e, 10)
	e.StopAll(0.1)
	out := render(e, 150)
	if out[120] != 0 {
		t.Fatal("stop tutto: dopo il fade le voci devono essere mute")
	}
	waitEvent(t, e, EventEnded, a)
	waitEvent(t, e, EventEnded, b)

	c := start(t, e, prepare(t, e, 5000, constant(0.5), 0, -1), VoiceParams{FadeOut: 3})
	render(e, 10)
	e.CutAll()
	out = render(e, 20)
	if out[10] != 0 {
		t.Fatal("stop secco di tutto: muto in 5 ms")
	}
	if ev := waitEvent(t, e, EventEnded, c); ev.Reason != EndCut {
		t.Fatalf("motivo %v", ev.Reason)
	}
}

func TestPlayRealFile(t *testing.T) {
	e := New(48000)
	defer e.Close()
	c, err := e.PrepareFile("../../testdata/tone-44k-stereo.flac", 0.25, 0.75)
	if err != nil {
		t.Fatal(err)
	}
	if l := c.Length(); l < 23900 || l > 24100 {
		t.Fatalf("clip da 0,5 s a 48 kHz: %d frame", l)
	}
	id, _ := e.Start(c, VoiceParams{})
	buf := make([]float32, 512*Channels)
	var peak float64
	for range 60 {
		e.Render(buf)
		for _, x := range buf {
			peak = math.Max(peak, math.Abs(float64(x)))
		}
	}
	if math.Abs(peak-0.0884) > 0.005 {
		t.Fatalf("picco %v, voglio ~0,088", peak)
	}
	waitEvent(t, e, EventEnded, id)
}

func TestVoiceCompressor(t *testing.T) {
	e := newTestEngine(t)
	// Constant −6 dB, threshold −18, 3:1, attack 1 ms: at steady state −14 dB.
	c := prepare(t, e, 2000, constant(0.5), 0, -1)
	cp := dsp.CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 1, ReleaseMS: 10}
	id := start(t, e, c, VoiceParams{Compressor: &cp})
	out := render(e, 300)
	if got := dsp.LinearToDB(float64(out[len(out)-1])); math.Abs(got+14) > 0.05 {
		t.Fatalf("uscita compressa %.2f dB, voglio −14", got)
	}
	v := e.Voices()
	if len(v) != 1 || math.Abs(v[0].Reduction-8) > 0.05 {
		t.Fatalf("riduzione pubblicata: %+v", v)
	}
	if e.Voices()[0].Reduction > 8.05 {
		t.Fatal("la riduzione si azzera alla lettura")
	}

	// Turned off live: the reduction releases without jumps down to 0 dB.
	e.SetCompressor(id, nil)
	out = render(e, 1500) // release of the turned-off compressor: 150 ms
	for i := 1; i < len(out); i++ {
		if out[i] < out[i-1]-1e-6 {
			t.Fatalf("salto in discesa al frame %d: %v → %v", i, out[i-1], out[i])
		}
	}
	if !near(out[len(out)-1], 0.5, 1e-3) {
		t.Fatalf("compressore spento: %v", out[len(out)-1])
	}
}
