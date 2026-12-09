package engine

import (
	"math"
	"testing"
)

// TestToneContinuousAcrossBlocks rende il tono a blocchi come il driver e
// verifica che non ci siano salti tra un campione e l'altro.
func TestToneContinuousAcrossBlocks(t *testing.T) {
	bus := NewBus(rate)
	tone := NewTone(440, -18, rate)
	tone.SetEnabled(true)
	bus.SetRenderer(tone)
	bus.SetMasterDB(-6)

	const block = 256
	buf := make([]float32, block*Channels)
	var prev float32
	// Massimo salto ammesso per una sinusoide a 440 Hz di ampiezza A: 2πfA/rate.
	maxStep := 2 * math.Pi * 440 * 0.126 / rate * 1.05
	for n := range 400 {
		bus.Process(buf)
		for i := 0; i < len(buf); i += Channels {
			if n > 10 { // dopo le rampe iniziali
				if d := math.Abs(float64(buf[i] - prev)); d > maxStep {
					t.Fatalf("blocco %d campione %d: salto %.4f > %.4f", n, i/Channels, d, maxStep)
				}
			}
			prev = buf[i]
		}
	}
}
