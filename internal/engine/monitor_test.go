package engine

import (
	"math"
	"testing"
)

// simulateMonitor fa girare uno scrittore (bus a srcRate, blocchi di
// srcBlock frame, con il clock spostato di drift) e un lettore (monitor a
// dstRate, blocchi di dstBlock) per seconds secondi di tempo simulato, con un
// seno a 440 Hz. Restituisce l'uscita del lettore.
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

// maxJump è il salto più grande tra due campioni consecutivi del canale
// sinistro, dopo skip frame.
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
			// Seno a 440 Hz con ampiezza 0,5: tra due campioni a 44,1 kHz il
			// salto massimo è ~0,031. Un buco o un salto si vedrebbe.
			if j := maxJump(out, tc.dstRate); j > 0.04 {
				t.Fatalf("discontinuità: salto %.3f", j)
			}
			// Il riempimento resta vicino all'obiettivo (la deriva lo sposta
			// di poco: la correzione è proporzionale).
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
	// Lo scrittore si blocca: il lettore svuota, sfuma e si ferma.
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
	// Lo scrittore riparte con un arretrato enorme: si riparte dall'obiettivo.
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
	for range 10 { // trabocca: i blocchi in più si scartano
		bus.Process(make([]float32, 512*Channels))
	}
	if !tap.Overflowed() || tap.Available() > tap.CapacityFrames() {
		t.Fatal("overflow segnalato, capacità rispettata")
	}
}
