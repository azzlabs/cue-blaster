package engine

import (
	"math"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

const rate = 48000

type constRenderer float32

func (c constRenderer) Render(buf []float32) {
	for i := range buf {
		buf[i] = float32(c)
	}
}

func peak(buf []float32) float64 {
	p := 0.0
	for _, v := range buf {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

func TestBusSilentWithoutRenderer(t *testing.T) {
	b := NewBus(rate)
	buf := []float32{1, 1, 1, 1}
	b.Process(buf)
	if peak(buf) != 0 {
		t.Fatal("senza renderer il bus deve produrre silenzio")
	}
}

func TestBusMasterRamp(t *testing.T) {
	b := NewBus(rate)
	b.SetRenderer(constRenderer(1))
	rampFrames := int(masterRampSeconds * rate)

	buf := make([]float32, 256*Channels)
	b.Process(buf)
	if buf[0] != 1 {
		t.Fatalf("a 0 dB il segnale passa invariato, ho %v", buf[0])
	}

	b.SetMasterDB(-6.0206)
	buf = make([]float32, (rampFrames+10)*Channels)
	b.Process(buf)

	// Primo frame: appena sotto 1 (niente salti).
	if buf[0] >= 1 || buf[0] < 0.99 {
		t.Fatalf("primo frame dopo il cambio = %v, atteso appena sotto 1", buf[0])
	}
	// Monotono decrescente durante la rampa, uguale su L e R.
	for i := Channels; i < rampFrames*Channels; i += Channels {
		if buf[i] > buf[i-Channels] || buf[i] != buf[i+1] {
			t.Fatalf("rampa non monotona o canali diversi al frame %d", i/Channels)
		}
	}
	// Fine rampa: 0.5.
	if got := buf[len(buf)-1]; math.Abs(float64(got)-0.5) > 1e-4 {
		t.Fatalf("fine rampa = %v, voglio 0.5", got)
	}
}

func TestBusMasterSilence(t *testing.T) {
	b := NewBus(rate)
	b.SetRenderer(constRenderer(1))
	b.SetMasterDB(dsp.MinDB)
	buf := make([]float32, rate/10*Channels)
	b.Process(buf)
	if buf[len(buf)-1] != 0 {
		t.Fatal("a −∞ dB l'uscita deve essere muta dopo la rampa")
	}
}

func TestBusTakePeak(t *testing.T) {
	b := NewBus(rate)
	b.SetRenderer(constRenderer(-0.5))
	b.Process(make([]float32, 64))
	if p := b.TakePeak(); p != 0.5 {
		t.Fatalf("picco = %v, voglio 0.5", p)
	}
	if p := b.TakePeak(); p != 0 {
		t.Fatalf("dopo la lettura il picco va azzerato, ho %v", p)
	}
}

func TestToneOnOffWithoutClicks(t *testing.T) {
	tone := NewTone(440, -18, rate)
	buf := make([]float32, 1024*Channels)

	tone.Render(buf)
	if peak(buf) != 0 {
		t.Fatal("il tono spento deve essere silenzioso")
	}

	tone.SetEnabled(true)
	buf = make([]float32, rate*Channels) // 1 s
	tone.Render(buf)
	want := dsp.DBToLinear(-18)
	if p := peak(buf); math.Abs(p-want) > 1e-3 {
		t.Fatalf("picco = %v, voglio %v", p, want)
	}
	// Inizio graduale: nei primi 2 ms il segnale resta molto sotto il livello pieno.
	if p := peak(buf[:rate/500*Channels]); p > want*0.2 {
		t.Fatalf("attacco troppo brusco: picco nei primi 2 ms = %v", p)
	}

	tone.SetEnabled(false)
	buf = make([]float32, rate/10*Channels)
	tone.Render(buf)
	if p := peak(buf[len(buf)-Channels*100:]); p != 0 {
		t.Fatalf("dopo lo spegnimento deve tornare il silenzio, picco %v", p)
	}
}
