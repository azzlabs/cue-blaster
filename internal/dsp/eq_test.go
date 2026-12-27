package dsp

import (
	"math"
	"testing"
)

// sineGainDB measures the EQ gain on a sine at f Hz.
func sineGainDB(g EQGains, f float64) float64 {
	const rate = 48000
	e := NewEQ(g, rate)
	var in, out float64
	n := rate // 1 s; the first tenth is discarded (transient)
	for i := range n {
		v := float32(0.5 * math.Sin(2*math.Pi*f*float64(i)/rate))
		l, _ := e.Process(v, v)
		if i > n/10 {
			in += float64(v) * float64(v)
			out += float64(l) * float64(l)
		}
	}
	return 10 * math.Log10(out/in)
}

func TestEQBandGain(t *testing.T) {
	for i, f := range EQBands {
		var g EQGains
		g[i] = 9
		got := sineGainDB(g, f)
		if math.Abs(got-9) > 0.3 { // neighboring bands are at 0: at the center the full gain applies
			t.Fatalf("banda %g Hz: %.2f dB", f, got)
		}
		if r := EQResponseDB(g, f); math.Abs(r-got) > 0.3 {
			t.Fatalf("risposta calcolata %.2f, misurata %.2f", r, got)
		}
	}
	// Two octaves above the band the effect is small.
	var g EQGains
	g[5] = -12 // 1 kHz
	if got := sineGainDB(g, 4000); math.Abs(got) > 1.5 {
		t.Fatalf("4 kHz con −12 a 1 kHz: %.2f dB", got)
	}
}

func TestEQFlatIsTransparent(t *testing.T) {
	e := NewEQ(EQGains{}, 48000)
	if !e.Idle() {
		t.Fatal("piatto = inattivo")
	}
	if l, r := e.Process(0.3, -0.2); l != 0.3 || r != -0.2 {
		t.Fatal("piatto non cambia il segnale")
	}
	if math.Abs(EQResponseDB(EQGains{}, 1234)) > 1e-9 {
		t.Fatal("risposta piatta")
	}
}

func TestEQLiveChangeStaysStable(t *testing.T) {
	e := NewEQ(EQGains{}, 48000)
	for i := range 48000 * 2 {
		if i%480 == 0 { // a different gain every 10 ms, as when dragging the sliders
			var g EQGains
			for b := range g {
				g[b] = 12 * math.Sin(float64(i)/7000+float64(b))
			}
			e.SetGains(g)
		}
		v := float32(0.5 * math.Sin(float64(i)*0.05))
		l, r := e.Process(v, v)
		if math.IsNaN(float64(l)) || math.Abs(float64(l)) > 8 || math.Abs(float64(r)) > 8 {
			t.Fatalf("instabile al campione %d: %v", i, l)
		}
	}
}

func TestCompCurve(t *testing.T) {
	p := CompParams{ThresholdDB: -20, Ratio: 4, KneeDB: 0, MakeupDB: 3, AttackMS: 10, ReleaseMS: 100}
	if got := CompCurveDB(p, -30); got != -27 {
		t.Fatalf("sotto soglia: %v", got)
	}
	if got := CompCurveDB(p, 0); math.Abs(got-(-20+5+3)) > 1e-9 {
		t.Fatalf("sopra soglia: %v", got)
	}
}
