package dsp

import "math"

// CompParams sono i parametri di un compressore (vedi
// specs/06-dinamica-livellamento.md#compressore-per-cue).
type CompParams struct {
	ThresholdDB float64 // −60 … 0
	Ratio       float64 // 1 … 20 (20 = ∞)
	AttackMS    float64 // 0,1 … 200
	ReleaseMS   float64 // 10 … 2000
	KneeDB      float64 // 0 … 24
	MakeupDB    float64 // 0 … 24
}

// makeupSmoothMS è la costante di tempo dei cambi di makeup durante la
// riproduzione (evita i click trascinando il cursore).
const makeupSmoothMS = 20

// NeutralComp sono parametri che non cambiano il segnale: un compressore
// spento suona così (la riduzione in corso si rilascia senza salti).
var NeutralComp = CompParams{ThresholdDB: 0, Ratio: 1, AttackMS: 10, ReleaseMS: 150}

// MaxRatio è il rapporto trattato come ∞ (il compressore diventa un limiter).
const MaxRatio = 20.0

// Compressor è un compressore feed-forward stereo collegato: rileva il picco
// del più forte tra L e R e applica la stessa riduzione ai due canali.
// L'inviluppo attack/release lavora in dominio logaritmico sulla riduzione di
// guadagno (rilevatore "decoupled", Giannoulis et al. 2012).
type Compressor struct {
	rate   float64
	thr    float64
	slope  float64 // 1/ratio − 1 (≤ 0)
	knee   float64
	makeup float64 // obiettivo del makeup (dB)
	mkCur  float64 // makeup corrente, che segue l'obiettivo in ~20 ms
	aMk    float64
	aAtk   float64
	aRel   float64

	gr    float64 // riduzione corrente in dB (≤ 0)
	maxGR float64 // riduzione massima dall'ultima lettura (≤ 0)
}

// NewCompressor crea un compressore alla frequenza indicata.
func NewCompressor(p CompParams, sampleRate int) *Compressor {
	c := &Compressor{rate: float64(sampleRate)}
	c.aMk = timeCoef(makeupSmoothMS, c.rate)
	c.SetParams(p)
	c.mkCur = c.makeup
	return c
}

// SetParams cambia i parametri senza azzerare lo stato (si può fare durante
// la riproduzione).
func (c *Compressor) SetParams(p CompParams) {
	c.thr = p.ThresholdDB
	r := max(p.Ratio, 1)
	if r >= MaxRatio {
		c.slope = -1
	} else {
		c.slope = 1/r - 1
	}
	c.knee = max(p.KneeDB, 0)
	c.makeup = p.MakeupDB
	c.aAtk = timeCoef(p.AttackMS, c.rate)
	c.aRel = timeCoef(p.ReleaseMS, c.rate)
}

func timeCoef(ms, rate float64) float64 {
	if ms <= 0 {
		return 0
	}
	return math.Exp(-1 / (ms / 1000 * rate))
}

// gainComputer restituisce la riduzione statica (dB, ≤ 0) per un livello x dB.
func (c *Compressor) gainComputer(x float64) float64 {
	d := x - c.thr
	switch {
	case 2*d < -c.knee:
		return 0
	case c.knee > 0 && 2*math.Abs(d) <= c.knee:
		k := d + c.knee/2
		return c.slope * k * k / (2 * c.knee)
	default:
		return c.slope * d
	}
}

// Process comprime una coppia di campioni.
func (c *Compressor) Process(l, r float32) (float32, float32) {
	a := math.Max(math.Abs(float64(l)), math.Abs(float64(r)))
	target := 0.0
	if a > 1e-6 { // sotto −120 dBFS la riduzione è comunque nulla
		target = c.gainComputer(20 * math.Log10(a))
	}
	if target < c.gr {
		c.gr = c.aAtk*c.gr + (1-c.aAtk)*target
	} else {
		c.gr = c.aRel*c.gr + (1-c.aRel)*target
	}
	if c.gr < c.maxGR {
		c.maxGR = c.gr
	}
	c.mkCur = c.makeup + c.aMk*(c.mkCur-c.makeup)
	g := float32(math.Pow(10, (c.gr+c.mkCur)/20))
	return l * g, r * g
}

// Idle dice se il compressore non cambia il segnale (rapporto 1, nessuna
// riduzione né makeup in corso): chi lo usa può saltarlo.
func (c *Compressor) Idle() bool {
	return c.slope == 0 && c.gr > -1e-4 && math.Abs(c.mkCur) < 1e-4 && c.makeup == 0
}

// Reduction restituisce la riduzione corrente in dB (≥ 0).
func (c *Compressor) Reduction() float64 { return -c.gr }

// TakeMaxReduction restituisce la riduzione massima (dB, ≥ 0) dall'ultima
// chiamata e la azzera.
func (c *Compressor) TakeMaxReduction() float64 {
	v := -c.maxGR
	c.maxGR = c.gr
	return v
}
