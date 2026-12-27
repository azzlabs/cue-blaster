package dsp

import "math"

// Parametri del limiter master (vedi specs/06-dynamics-and-leveling.md#master-limiter).
const (
	LimiterCeilingDB   = -1.0
	LimiterLookaheadMS = 1.5
	LimiterReleaseMS   = 50.0
)

// Limiter è un limiter stereo con lookahead, sul picco campione: nessun
// campione in uscita supera il ceiling. L'audio è ritardato di L frame
// (lookahead); il guadagno richiesto da ogni campione viene tenuto al minimo
// per L+1 frame, rilasciato con una costante di tempo e mediato su L+1 frame,
// così scende in modo graduale e arriva al valore richiesto esattamente
// quando il campione esce.
//
// Il ritardo c'è sempre, anche da spento: accendere e spegnere non sposta
// l'audio nel tempo (da spento il guadagno torna a 1 con il rilascio).
type Limiter struct {
	ceiling float64
	aRel    float64
	n       int // L+1

	delay []float32 // L frame interleaved
	dIdx  int

	req  []float64 // guadagni richiesti (L+1)
	avg  []float64 // inviluppo da mediare (L+1)
	idx  int
	sum  float64
	env  float64
	maxR float64 // riduzione massima (lineare, 1 − guadagno) dall'ultima lettura

	enabled bool
}

// NewLimiter crea un limiter con i parametri del master.
func NewLimiter(sampleRate int) *Limiter {
	look := max(int(LimiterLookaheadMS/1000*float64(sampleRate)+0.5), 1)
	l := &Limiter{
		ceiling: DBToLinear(LimiterCeilingDB),
		aRel:    timeCoef(LimiterReleaseMS, float64(sampleRate)),
		n:       look + 1,
		delay:   make([]float32, look*2),
		req:     make([]float64, look+1),
		avg:     make([]float64, look+1),
		env:     1,
		enabled: true,
	}
	for i := range l.n {
		l.req[i], l.avg[i] = 1, 1
	}
	l.sum = float64(l.n)
	return l
}

// SetEnabled accende o spegne il limiter (solo dal thread audio).
func (l *Limiter) SetEnabled(on bool) { l.enabled = on }

// Latency restituisce il ritardo introdotto, in frame.
func (l *Limiter) Latency() int { return l.n - 1 }

// Process limita buf (interleaved stereo) sul posto.
func (l *Limiter) Process(buf []float32) {
	for i := 0; i+1 < len(buf); i += 2 {
		in0, in1 := buf[i], buf[i+1]

		// Guadagno richiesto da questo campione.
		g := 1.0
		if l.enabled {
			if a := math.Max(math.Abs(float64(in0)), math.Abs(float64(in1))); a > l.ceiling {
				g = l.ceiling / a
			}
		}
		l.req[l.idx] = g

		// Minimo sugli ultimi L+1 guadagni richiesti.
		hold := 1.0
		for _, v := range l.req {
			hold = math.Min(hold, v)
		}
		// Attacco immediato, rilascio esponenziale: l'inviluppo non supera mai hold.
		if hold < l.env {
			l.env = hold
		} else {
			l.env = hold - l.aRel*(hold-l.env)
		}
		// Media mobile su L+1 frame.
		l.sum += l.env - l.avg[l.idx]
		l.avg[l.idx] = l.env
		l.idx++
		if l.idx == l.n {
			l.idx = 0
			l.sum = 0 // ricalcolo esatto a ogni giro: niente deriva
			for _, v := range l.avg {
				l.sum += v
			}
		}
		gain := l.sum / float64(l.n)
		if r := 1 - gain; r > l.maxR {
			l.maxR = r
		}

		// Uscita: il campione entrato L frame fa.
		out0, out1 := l.delay[l.dIdx], l.delay[l.dIdx+1]
		l.delay[l.dIdx], l.delay[l.dIdx+1] = in0, in1
		l.dIdx += 2
		if l.dIdx == len(l.delay) {
			l.dIdx = 0
		}
		buf[i] = float32(float64(out0) * gain)
		buf[i+1] = float32(float64(out1) * gain)
	}
}

// TakeMaxReduction restituisce la riduzione massima in dB (≥ 0) dall'ultima
// chiamata e la azzera.
func (l *Limiter) TakeMaxReduction() float64 {
	r := l.maxR
	l.maxR = 0
	if r <= 0 {
		return 0
	}
	return -LinearToDB(1 - r)
}
