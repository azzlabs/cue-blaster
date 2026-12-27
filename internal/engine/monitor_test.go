package engine

import (
	"math"
	"testing"
)

// simulateMonitor runs a writer (bus at srcRate, blocks of
// srcBlock frames, with the clock shifted by drift) and a reader (monitor at
// dstRate, blocks of dstBlock) for seconds seconds of simulated time, with a
// 440 Hz sine. It returns the reader's output.
func simulateMonitor(t *testing.T, srcRate, srcBlock, dstRate, dstBlock int, drift, seconds float64) ([]float32, *Monitor) {
	t.Helper()
	bus := NewBus(srcRate)
	bus.SetLimiter(false)
	phase := 0.0
	bus.SetRenderer(rendererFunc(func(buf []float32) {
		for i := 0; i < len(buf); i += Channels {
			v := float32(0.5 * math.Sin(phase))
			phase += 2 * math.Pi * 440 / float64(srcRate)
			buf[i], buf[i+1] = v, v
		}
	}))
	tap := NewTap(srcRate)
	bus.SetTap(tap)
	mon := NewMonitor(tap, dstRate)

	srcPeriod := float64(srcBlock) / (float64(srcRate) * (1 + drift))
	dstPeriod := float64(dstBlock) / float64(dstRate)
	src := make([]float32, srcBlock*Channels)
	var out []float32
	nextSrc, nextDst := 0.0, 0.0
	for nextDst < seconds {
		if nextSrc <= nextDst {
			bus.Process(src)
			nextSrc += srcPeriod
			continue
		}
		dst := make([]float32, dstBlock*Channels)
		mon.Mix(dst)
		out = append(out, dst...)
		nextDst += dstPeriod
	}
	return out, mon
}

type rendererFunc func([]float32)

func (f rendererFunc) Render(buf []float32) { f(buf) }

// maxJump is the largest jump between two consecutive samples of the left
// channel, after skip frames.
func maxJump(out []float32, skip int) float64 {
	j := 0.0
	for i := (skip + 1) * Channels; i < len(out); i += Channels {
		j = math.Max(j, math.Abs(float64(out[i]-out[i-Channels])))
	}
	return j
}

func TestMonitorTracksDrift(t *testing.T) {
	for _, tc := range []struct {
		name              string
		srcRate, srcBlock int
		dstRate, dstBlock int
		drift             float64
	}{
		{"stessa frequenza, +0,1 %", 48000, 512, 48000, 512, 0.001},
		{"stessa frequenza, −0,1 %", 48000, 512, 48000, 256, -0.001},
		{"48 → 44,1 kHz, blocchi diversi", 48000, 1024, 44100, 441, 0.0005},
		{"44,1 → 48 kHz", 44100, 256, 48000, 2048, -0.0005},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, mon := simulateMonitor(t, tc.srcRate, tc.srcBlock, tc.dstRate, tc.dstBlock, tc.drift, 30)
			if mon.Underruns != 0 {
				t.Fatalf("buffer vuoto %d volte", mon.Underruns)
			}
			// 440 Hz sine with amplitude 0.5: between two samples at 44.1 kHz the
			// maximum jump is ~0.031. A gap or a jump would show.
			if j := maxJump(out, tc.dstRate); j > 0.04 {
				t.Fatalf("discontinuità: salto %.3f", j)
			}
			// The fill stays close to the target (the drift moves it
			// a little: the correction is proportional).
			target := mon.targetFrames(tc.dstBlock)
			if math.Abs(mon.fill-target) > 0.5*target {
				t.Fatalf("riempimento %.0f lontano dall'obiettivo %.0f", mon.fill, target)
			}
		})
	}
}

func TestMonitorRecoversFromStall(t *testing.T) {
	bus := NewBus(48000)
	bus.SetRenderer(rendererFunc(func(buf []float32) {
		for i := range buf {
			buf[i] = 0.25
		}
	}))
	tap := NewTap(48000)
	bus.SetTap(tap)
	mon := NewMonitor(tap, 48000)
	src := make([]float32, 512*Channels)
	dst := make([]float32, 512*Channels)
	feed := func(n int) {
		for range n {
			bus.Process(src)
		}
	}
	feed(8)
	mon.Mix(dst)
	feed(1)
	mon.Mix(dst)
	// The writer stalls: the reader drains, fades and stops.
	for range 20 {
		clear(dst)
		mon.Mix(dst)
	}
	if mon.Underruns == 0 || mon.running {
		t.Fatal("senza dati il monitor si ferma")
	}
	if dst[len(dst)-1] != 0 {
		t.Fatal("fermo: silenzio")
	}
	// The writer restarts with a huge backlog: restart from the target.
	feed(200)
	clear(dst)
	mon.Mix(dst)
	if !mon.running {
		t.Fatal("riparte quando torna l'audio")
	}
	if avail := tap.Available(); float64(avail) > 2*mon.targetFrames(512) {
		t.Fatalf("arretrato non scartato: %d frame", avail)
	}
	if dst[0] > 0.01 {
		t.Fatal("ripartenza con dissolvenza, non a gradino")
	}
}

func TestTapInactiveDoesNotCopy(t *testing.T) {
	bus := NewBus(48000)
	tap := NewTap(1024)
	bus.SetTap(tap)
	bus.Process(make([]float32, 512*Channels))
	if tap.Available() != 0 {
		t.Fatal("senza lettore la presa non copia")
	}
	tap.SetActive(true)
	for range 10 { // overflows: the extra blocks are discarded
		bus.Process(make([]float32, 512*Channels))
	}
	if !tap.Overflowed() || tap.Available() > tap.CapacityFrames() {
		t.Fatal("overflow segnalato, capacità rispettata")
	}
}
