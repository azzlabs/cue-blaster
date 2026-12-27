package dsp

import "math"

// Curve is the shape of a fade (see specs/03-audio-engine.md#fade-curves).
type Curve uint8

// Available curves.
const (
	CurveEqualPower  Curve = iota // sin(x·π/2): crossfade without a volume dip (default)
	CurveLinear                   // x
	CurveExponential              // linear in dB, from −60 dB to 0 dB
)

// exponentialFloorDB is the starting point of the exponential curve.
const exponentialFloorDB = -60.0

// Shape returns the gain for position x ∈ [0, 1] of a
// fade-in. The fade-out uses the same function with x
// going down from 1 to 0 (mirrored curve), so a stop during a fade-in
// restarts from the current gain without jumps.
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

// ParseCurve converts the name used in the show file.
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

// String returns the name used in the show file.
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
