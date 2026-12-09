package dsp

import "math"

// Curve è la forma di una dissolvenza (vedi specs/03-motore-audio.md#curve-di-dissolvenza).
type Curve uint8

// Curve disponibili.
const (
	CurveEqualPower  Curve = iota // sin(x·π/2): crossfade senza buco di volume (default)
	CurveLinear                   // x
	CurveExponential              // lineare in dB, da −60 dB a 0 dB
)

// exponentialFloorDB è il punto di partenza della curva esponenziale.
const exponentialFloorDB = -60.0

// Shape restituisce il guadagno per la posizione x ∈ [0, 1] di una
// dissolvenza in entrata. La dissolvenza in uscita usa la stessa funzione con x
// che scende da 1 a 0 (curva speculare), così uno stop durante un fade-in
// riparte dal guadagno corrente senza salti.
func (c Curve) Shape(x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	switch c {
	case CurveLinear:
		return x
	case CurveExponential:
		return math.Pow(10, (1-x)*exponentialFloorDB/20)
	default:
		return math.Sin(x * math.Pi / 2)
	}
}

// ParseCurve converte il nome usato nel file di show.
func ParseCurve(s string) (Curve, bool) {
	switch s {
	case "equal_power", "":
		return CurveEqualPower, true
	case "linear":
		return CurveLinear, true
	case "exponential":
		return CurveExponential, true
	}
	return CurveEqualPower, false
}

// String restituisce il nome usato nel file di show.
func (c Curve) String() string {
	switch c {
	case CurveLinear:
		return "linear"
	case CurveExponential:
		return "exponential"
	default:
		return "equal_power"
	}
}
