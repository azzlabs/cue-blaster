package engine

import (
	"testing"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// startMany starts n voices with fades and marks, all served from the preroll.
func startMany(tb testing.TB, e *Engine, n int) {
	tb.Helper()
	c, err := e.PrepareSource(opener(60*48000, constant(0.01)), 0, -1)
	if err != nil {
		tb.Fatal(err)
	}
	for i := range n {
		_, err := e.Start(c, VoiceParams{
			GainDB: -6, FadeIn: 0.5, FadeOut: 2, FadeOutAtEnd: true,
			Curve: dsp.Curve(i % 3), Marks: []float64{30},
		})
		if err != nil {
			tb.Fatal(err)
		}
	}
}

// TestRenderDoesNotAllocate: the audio thread must not allocate (see
// specs/01-architecture.md#threads-and-concurrency).
func TestRenderDoesNotAllocate(t *testing.T) {
	e := New(48000)
	defer e.Close()
	startMany(t, e, 16)
	buf := make([]float32, 512*Channels)
	e.Render(buf) // enters the mixer
	allocs := testing.AllocsPerRun(200, func() { e.Render(buf) })
	if allocs != 0 {
		t.Fatalf("Render allocates %.1f times per block", allocs)
	}
}

// BenchmarkRender64Voices measures a 512-frame block (10.7 ms at 48 kHz) with
// 64 active voices.
func BenchmarkRender64Voices(b *testing.B) {
	e := New(48000)
	defer e.Close()
	startMany(b, e, MaxVoices)
	buf := make([]float32, 512*Channels)
	e.Render(buf)
	b.ResetTimer()
	for b.Loop() {
		e.Render(buf)
	}
}
