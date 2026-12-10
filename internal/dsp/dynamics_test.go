package dsp

import (
	"math"
	"math/rand"
	"testing"
)

// steady fa passare un livello costante finché l'inviluppo si assesta e
// restituisce il livello di uscita in dB.
func steady(c *Compressor, level float64) float64 {
	var out float32
	for range 48000 {
		out, _ = c.Process(float32(level), float32(-level))
	}
	return LinearToDB(math.Abs(float64(out)))
}

func TestCompressorStaticCurve(t *testing.T) {
	cases := []struct {
		name string
		p    CompParams
		in   float64 // dB
		want float64 // dB
	}{
		{"sotto soglia", CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150}, -24, -24},
		{"sopra soglia 3:1", CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150}, -6, -14},
		{"∞:1", CompParams{ThresholdDB: -18, Ratio: 20, AttackMS: 10, ReleaseMS: 150}, -6, -18},
		{"makeup", CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150, MakeupDB: 4}, -6, -10},
		{"ginocchio sulla soglia", CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150, KneeDB: 6}, -18, -18.5},
		{"oltre il ginocchio", CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 150, KneeDB: 6}, -6, -14},
		{"1:1", CompParams{ThresholdDB: -40, Ratio: 1, AttackMS: 10, ReleaseMS: 150}, -6, -6},
	}
	for _, x := range cases {
		c := NewCompressor(x.p, 48000)
		if got := steady(c, DBToLinear(x.in)); math.Abs(got-x.want) > 0.01 {
			t.Errorf("%s: %.3f dB, voglio %.3f", x.name, got, x.want)
		}
	}
}

func TestCompressorTimeConstants(t *testing.T) {
	const rate = 48000
	c := NewCompressor(CompParams{ThresholdDB: -18, Ratio: 3, AttackMS: 10, ReleaseMS: 100}, rate)
	// Gradino da −30 a −6 dB: la riduzione finale è 8 dB, e dopo un tempo
	// di attacco ne ha fatto il 63 %.
	steady(c, DBToLinear(-30))
	for range 10 * rate / 1000 {
		c.Process(float32(DBToLinear(-6)), 0)
	}
	if got := c.Reduction(); math.Abs(got-8*(1-math.Exp(-1))) > 0.05 {
		t.Errorf("attacco: riduzione %.3f dB", got)
	}
	steady(c, DBToLinear(-6))
	for range 100 * rate / 1000 {
		c.Process(float32(DBToLinear(-30)), 0)
	}
	if got := c.Reduction(); math.Abs(got-8*math.Exp(-1)) > 0.05 {
		t.Errorf("rilascio: riduzione %.3f dB", got)
	}
	if m := c.TakeMaxReduction(); math.Abs(m-8) > 0.01 {
		t.Errorf("riduzione massima %.3f", m)
	}
	if m := c.TakeMaxReduction(); m > 3 {
		t.Errorf("dopo la lettura il massimo riparte dal valore corrente: %.3f", m)
	}
}

func TestCompressorLinked(t *testing.T) {
	// La riduzione è la stessa sui due canali: il rapporto L/R non cambia.
	c := NewCompressor(CompParams{ThresholdDB: -20, Ratio: 4, AttackMS: 1, ReleaseMS: 50}, 48000)
	for i := range 48000 {
		s := float32(0.8 * math.Sin(float64(i)*0.05))
		l, r := c.Process(s, s/4)
		if s != 0 && math.Abs(float64(l/r)-4) > 1e-4 {
			t.Fatalf("immagine stereo spostata: %v %v", l, r)
		}
	}
}

func TestLimiterCeiling(t *testing.T) {
	const rate = 48000
	l := NewLimiter(rate)
	ceil := DBToLinear(LimiterCeilingDB)
	rng := rand.New(rand.NewSource(1))
	buf := make([]float32, 512*2)
	var maxOut float64
	for blk := range 400 {
		for i := 0; i < len(buf); i += 2 {
			n := float64(blk*512 + i/2)
			// Sinusoidi oltre il fondo scala con transitori casuali.
			v := 1.6*math.Sin(n*0.01) + 0.4*math.Sin(n*0.13)
			if rng.Intn(500) == 0 {
				v *= 2.5
			}
			buf[i], buf[i+1] = float32(v), float32(-0.7*v)
		}
		l.Process(buf)
		for _, v := range buf {
			maxOut = math.Max(maxOut, math.Abs(float64(v)))
		}
	}
	if maxOut > ceil*(1+1e-6) {
		t.Fatalf("picco in uscita %.6f oltre il ceiling %.6f", maxOut, ceil)
	}
	if r := l.TakeMaxReduction(); r < 6 {
		t.Fatalf("riduzione massima %.2f dB", r)
	}
}

func TestLimiterTransparentAndDelayed(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		l := NewLimiter(48000)
		l.SetEnabled(enabled)
		lat := l.Latency()
		if lat != 72 {
			t.Fatalf("lookahead %d frame", lat)
		}
		in := make([]float32, 4800*2)
		for i := range 4800 {
			v := float32(0.5 * math.Sin(float64(i)*0.02))
			if !enabled && i == 3000 {
				v = 3 // spento: passa anche oltre il fondo scala
			}
			in[2*i], in[2*i+1] = v, -v
		}
		out := append([]float32(nil), in...)
		l.Process(out)
		for i := lat; i < 4800; i++ {
			if out[2*i] != in[2*(i-lat)] || out[2*i+1] != in[2*(i-lat)+1] {
				t.Fatalf("acceso=%v: frame %d diverso (%v, voglio %v)", enabled, i, out[2*i], in[2*(i-lat)])
			}
		}
		if r := l.TakeMaxReduction(); r != 0 {
			t.Fatalf("riduzione senza bisogno: %v", r)
		}
	}
}
