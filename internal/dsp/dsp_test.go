package dsp

import (
	"math"
	"testing"
)

func TestDBConversions(t *testing.T) {
	cases := []struct{ db, lin float64 }{
		{0, 1},
		{-6.0206, 0.5},
		{-20, 0.1},
		{6.0206, 2},
	}
	for _, c := range cases {
		if got := DBToLinear(c.db); math.Abs(got-c.lin) > 1e-4 {
			t.Errorf("DBToLinear(%v) = %v, voglio %v", c.db, got, c.lin)
		}
		if got := LinearToDB(c.lin); math.Abs(got-c.db) > 1e-3 {
			t.Errorf("LinearToDB(%v) = %v, voglio %v", c.lin, got, c.db)
		}
	}
	if DBToLinear(MinDB) != 0 || DBToLinear(-500) != 0 {
		t.Error("sotto MinDB il guadagno deve essere 0")
	}
	if LinearToDB(0) != MinDB {
		t.Error("guadagno 0 deve valere MinDB")
	}
}

func TestRampReachesTargetExactly(t *testing.T) {
	r := NewRamp(0)
	r.Set(1, 4)
	want := []float64{0.25, 0.5, 0.75, 1, 1}
	for i, w := range want {
		if got := r.Next(); math.Abs(got-w) > 1e-12 {
			t.Fatalf("frame %d: %v, voglio %v", i, got, w)
		}
	}
	if !r.Done() {
		t.Fatal("la rampa dovrebbe essere finita")
	}
}

func TestRampRetargetFromCurrentValue(t *testing.T) {
	r := NewRamp(0)
	r.Set(1, 10)
	for range 5 {
		r.Next()
	}
	r.Set(0, 5) // nessun salto: riparte da 0.5
	if got := r.Next(); math.Abs(got-0.4) > 1e-12 {
		t.Fatalf("primo frame dopo il cambio = %v, voglio 0.4", got)
	}
}

func TestRampImmediate(t *testing.T) {
	r := NewRamp(1)
	r.Set(0.3, 0)
	if r.Value() != 0.3 || !r.Done() {
		t.Fatal("con 0 frame il cambio deve essere immediato")
	}
}

func TestSineFrequency(t *testing.T) {
	const rate = 48000
	s := NewSine(1000, rate)
	// Conta gli attraversamenti dello zero verso l'alto in un secondo.
	prev := s.Next()
	crossings := 0
	for range rate - 1 {
		v := s.Next()
		if prev < 0 && v >= 0 {
			crossings++
		}
		prev = v
	}
	if crossings < 999 || crossings > 1001 {
		t.Fatalf("attraversamenti = %d, voglio ~1000", crossings)
	}
}

func TestCurves(t *testing.T) {
	for _, c := range []Curve{CurveEqualPower, CurveLinear, CurveExponential} {
		if c.Shape(0) != 0 || c.Shape(1) != 1 || c.Shape(-1) != 0 || c.Shape(2) != 1 {
			t.Errorf("%s: estremi errati", c)
		}
		prev := 0.0
		for i := 1; i <= 100; i++ {
			v := c.Shape(float64(i) / 100)
			if v < prev {
				t.Fatalf("%s: non monotona a %d", c, i)
			}
			prev = v
		}
		if got, ok := ParseCurve(c.String()); !ok || got != c {
			t.Errorf("ParseCurve(%q) = %v", c.String(), got)
		}
	}
	// Equal power: a metà la somma delle potenze di entrata e uscita è 1.
	in, out := CurveEqualPower.Shape(0.5), CurveEqualPower.Shape(0.5)
	if math.Abs(in*in+out*out-1) > 1e-9 {
		t.Error("equal power: potenza non costante a metà")
	}
	// Esponenziale: a metà vale −30 dB.
	if db := LinearToDB(CurveExponential.Shape(0.5)); math.Abs(db+30) > 1e-9 {
		t.Errorf("esponenziale a metà = %.2f dB, voglio −30", db)
	}
}
