package engine

import (
	"math"
	"testing"
)

// TestToneContinuousAcrossBlocks renders the tone in blocks like the driver and
// checks that there are no jumps from one sample to the next.
func TestToneContinuousAcrossBlocks(t *testing.T) {
	bus := NewBus(rate)
	tone := NewTone(440, -18, rate)
	tone.SetEnabled(true)
	bus.SetRenderer(tone)
	bus.SetMasterDB(-6)

	const block = 256
	buf := make([]float32, block*Channels)
	var prev float32
	// Maximum jump allowed for a 440 Hz sine of amplitude A: 2πfA/rate.
	maxStep := 2 * math.Pi * 440 * 0.126 / rate * 1.05
	for n := range 400 {
		bus.Process(buf)
		for i := 0; i < len(buf); i += Channels {
			if n > 10 { // after the initial ramps
				if d := math.Abs(float64(buf[i] - prev)); d > maxStep {
					t.Fatalf("blocco %d campione %d: salto %.4f > %.4f", n, i/Channels, d, maxStep)
				}
			}
			prev = buf[i]
		}
	}
}
