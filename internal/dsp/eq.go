package dsp

import "math"

// EQ grafico a 10 bande d'ottava (vedi specs/06-dynamics-and-leveling.md#graphic-eq).

// EQBands sono le frequenze centrali delle bande (ISO, ottave).
var EQBands = [EQBandCount]float64{31.5, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// EQBandCount è il numero di bande.
const EQBandCount = 10

// EQMaxDB è il guadagno massimo (e, col segno meno, minimo) di una banda.
const EQMaxDB = 12.0

// eqQ è il fattore di merito delle bande: un'ottava di larghezza.
const eqQ = math.Sqrt2

// EQGains sono i guadagni delle bande in dB.
type EQGains [EQBandCount]float64

// Flat dice se tutte le bande sono a 0 dB.
func (g EQGains) Flat() bool { return g == EQGains{} }

type biquad struct {
	b0, b1, b2, a1, a2 float64 // normalizzati (a0 = 1)
	on                 bool
}

// peaking calcola un filtro peaking (Audio EQ Cookbook, R. Bristow-Johnson).
func peaking(f, gainDB, rate float64) biquad {
	if gainDB == 0 || f >= 0.45*rate {
		return biquad{}
	}
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * f / rate
	alpha := math.Sin(w0) / (2 * eqQ)
	cw := math.Cos(w0)
	a0 := 1 + alpha/a
	return biquad{
		b0: (1 + alpha*a) / a0, b1: -2 * cw / a0, b2: (1 - alpha*a) / a0,
		a1: -2 * cw / a0, a2: (1 - alpha/a) / a0, on: true,
	}
}

// response restituisce il modulo (lineare) del filtro alla frequenza f.
func (q biquad) response(f, rate float64) float64 {
	if !q.on {
		return 1
	}
	w := 2 * math.Pi * f / rate
	// H(z) con z = e^{jw}: numeratore e denominatore come numeri complessi.
	c1, s1 := math.Cos(w), math.Sin(w)
	c2, s2 := math.Cos(2*w), math.Sin(2*w)
	nr, ni := q.b0+q.b1*c1+q.b2*c2, -(q.b1*s1 + q.b2*s2)
	dr, di := 1+q.a1*c1+q.a2*c2, -(q.a1*s1 + q.a2*s2)
	return math.Sqrt((nr*nr + ni*ni) / (dr*dr + di*di))
}

// EQ è l'EQ grafico stereo di una voce. Forma diretta I: cambiare i
// coefficienti durante la riproduzione non rende instabile il filtro.
type EQ struct {
	rate  float64
	bands [EQBandCount]biquad
	// stato per banda e canale: x1, x2, y1, y2
	st   [EQBandCount][2][4]float64
	flat bool
}

// NewEQ crea un EQ alla frequenza indicata.
func NewEQ(g EQGains, sampleRate int) *EQ {
	e := &EQ{rate: float64(sampleRate)}
	e.SetGains(g)
	return e
}

// SetGains cambia i guadagni delle bande (anche durante la riproduzione).
func (e *EQ) SetGains(g EQGains) {
	for i, f := range EQBands {
		q := peaking(f, max(-EQMaxDB, min(EQMaxDB, g[i])), e.rate)
		if !q.on {
			e.st[i] = [2][4]float64{}
		}
		e.bands[i] = q
	}
	e.flat = g.Flat()
}

// Idle dice se l'EQ è piatto (chi lo usa può saltarlo).
func (e *EQ) Idle() bool { return e.flat }

// Process equalizza una coppia di campioni.
func (e *EQ) Process(l, r float32) (float32, float32) {
	x := [2]float64{float64(l), float64(r)}
	for i := range e.bands {
		q := &e.bands[i]
		if !q.on {
			continue
		}
		for c := range 2 {
			s := &e.st[i][c]
			y := q.b0*x[c] + q.b1*s[0] + q.b2*s[1] - q.a1*s[2] - q.a2*s[3]
			if math.Abs(y) < 1e-25 { // niente numeri denormali sulle code
				y = 0
			}
			s[1], s[0] = s[0], x[c]
			s[3], s[2] = s[2], y
			x[c] = y
		}
	}
	return float32(x[0]), float32(x[1])
}

// EQResponseDB restituisce la risposta (dB) dell'EQ con i guadagni g alla
// frequenza f (per il grafico dell'interfaccia).
func EQResponseDB(g EQGains, f float64) float64 {
	const rate = 48000
	m := 1.0
	for i, fc := range EQBands {
		m *= peaking(fc, max(-EQMaxDB, min(EQMaxDB, g[i])), rate).response(f, rate)
	}
	return 20 * math.Log10(m)
}

// CompCurveDB restituisce l'uscita statica (dB) del compressore p per un
// ingresso di x dB, makeup compreso (per il grafico dell'interfaccia).
func CompCurveDB(p CompParams, x float64) float64 {
	c := NewCompressor(p, 48000)
	return x + c.gainComputer(x) + p.MakeupDB
}
