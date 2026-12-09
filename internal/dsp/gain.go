// Package dsp contiene blocchi di elaborazione audio puri: niente I/O, niente
// allocazioni nei metodi chiamati dal thread audio.
package dsp

import "math"

// MinDB è il livello sotto il quale un guadagno è considerato silenzio (−∞).
const MinDB = -120.0

// DBToLinear converte decibel in guadagno lineare. Valori <= MinDB valgono 0.
func DBToLinear(db float64) float64 {
	if db <= MinDB {
		return 0
	}
	return math.Pow(10, db/20)
}

// LinearToDB converte un guadagno lineare in decibel. 0 restituisce MinDB.
func LinearToDB(g float64) float64 {
	if g <= 0 {
		return MinDB
	}
	db := 20 * math.Log10(g)
	if db < MinDB {
		return MinDB
	}
	return db
}

// Ramp porta un guadagno verso un obiettivo in modo lineare, un passo per frame,
// per evitare click e "zipper noise" quando un volume cambia.
type Ramp struct {
	current float64
	target  float64
	step    float64
	left    int
}

// NewRamp crea una rampa ferma sul valore indicato.
func NewRamp(value float64) Ramp {
	return Ramp{current: value, target: value}
}

// Set imposta un nuovo obiettivo da raggiungere in frames frame (0 = subito).
func (r *Ramp) Set(target float64, frames int) {
	r.target = target
	if frames <= 0 {
		r.current = target
		r.left = 0
		r.step = 0
		return
	}
	r.left = frames
	r.step = (target - r.current) / float64(frames)
}

// Next restituisce il guadagno per il frame corrente e avanza di un frame.
func (r *Ramp) Next() float64 {
	if r.left > 0 {
		r.current += r.step
		r.left--
		if r.left == 0 {
			r.current = r.target
		}
	}
	return r.current
}

// Value restituisce il guadagno corrente senza avanzare.
func (r *Ramp) Value() float64 { return r.current }

// Target restituisce l'obiettivo della rampa.
func (r *Ramp) Target() float64 { return r.target }

// Remaining restituisce i frame che mancano all'obiettivo.
func (r *Ramp) Remaining() int { return r.left }

// Done indica se la rampa ha raggiunto l'obiettivo.
func (r *Ramp) Done() bool { return r.left == 0 }
