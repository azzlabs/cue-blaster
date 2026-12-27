package engine

import "math"

// Monitor reads a tap and adds its audio to another output, with a different
// clock (see specs/03-audio-engine.md#room-in-phones). It keeps the ring
// buffer around a target fill with linear resampling
// whose ratio is corrected (within ±0.5 %) on the average fill. If the
// buffer underflows or overflows it restarts from the target with a short
// fade. Mix must be called from a single thread (the output's audio thread).
type Monitor struct {
	tap  *Tap
	rate int // sample rate of the output that reads

	srcRate int
	running bool
	fill    float64 // average fill (frames)
	ratio   float64 // current correction (1 = none)
	frac    float64
	a, b    [Channels]float32
	gain    float64
	target  float64 // gain that gain moves toward (0 or 1)

	// Statistics (for tests and diagnostics only, read from the same thread or with the
	// monitor stopped).
	Underruns int
	Resets    int
}

// Monitor parameters.
const (
	monitorTargetSeconds = 0.040
	monitorMaxCorrection = 0.005
	monitorGain          = 0.01  // correction per relative fill error
	monitorSmoothing     = 0.02  // weight of each read in the fill average
	monitorFadeSeconds   = 0.010 // start and stop fade
)

// NewMonitor creates a monitor on tap t for an output at rate Hz and turns
// the tap on.
func NewMonitor(t *Tap, rate int) *Monitor {
	t.SetActive(true)
	return &Monitor{tap: t, rate: rate, ratio: 1}
}

// Close turns the tap off.
func (m *Monitor) Close() { m.tap.SetActive(false) }

// targetFrames is the target fill in source frames: at least
// 40 ms, but enough to cover one writer block and one reader block.
func (m *Monitor) targetFrames(outFrames int) float64 {
	src := float64(m.srcRate)
	t := monitorTargetSeconds * src
	need := 1.5 * (float64(m.tap.BlockFrames()) + float64(outFrames)*src/float64(m.rate))
	return math.Max(t, need)
}

func (m *Monitor) reset() {
	m.running = false
	m.gain, m.target = 0, 0
	m.frac = 0
	m.ratio = 1
	m.Resets++
}

// Mix adds the tap's audio to buf (interleaved, Channels channels).
func (m *Monitor) Mix(buf []float32) {
	frames := len(buf) / Channels
	if frames == 0 {
		return
	}
	if r := m.tap.Rate(); r != m.srcRate {
		m.srcRate = r
		m.reset()
	}
	if m.srcRate == 0 {
		return
	}
	target := m.targetFrames(frames)
	if m.tap.Overflowed() && m.running {
		m.tap.Skip(int(target))
		m.reset()
	}
	avail := float64(m.tap.Available())
	if !m.running {
		if avail > 3*target || avail >= float64(m.tap.CapacityFrames())/2 {
			m.tap.Skip(int(target))
			avail = float64(m.tap.Available())
		}
		if avail < target || !m.tap.readFrame(&m.a) || !m.tap.readFrame(&m.b) {
			return
		}
		m.running, m.fill, m.target, m.frac = true, avail, 1, 0
	}

	m.fill += (avail - m.fill) * monitorSmoothing
	errRel := (m.fill - target) / target
	m.ratio = 1 + math.Max(-monitorMaxCorrection, math.Min(monitorMaxCorrection, monitorGain*errRel))
	step := float64(m.srcRate) / float64(m.rate) * m.ratio
	fadeStep := 1 / (monitorFadeSeconds * float64(m.rate))

	for i := 0; i < len(buf); i += Channels {
		if m.gain != m.target {
			if m.gain < m.target {
				m.gain = math.Min(m.target, m.gain+fadeStep)
			} else {
				m.gain = math.Max(m.target, m.gain-fadeStep)
			}
		}
		if m.gain > 0 {
			f := float32(m.frac)
			g := float32(m.gain)
			for c := range Channels {
				buf[i+c] += (m.a[c] + (m.b[c]-m.a[c])*f) * g
			}
		}
		m.frac += step
		for m.frac >= 1 {
			m.frac--
			m.a = m.b
			if !m.tap.readFrame(&m.b) {
				// Buffer empty: hold the last value while fading, then
				// restart when it is back at the target.
				m.frac = 0
				if m.target != 0 {
					m.target = 0
					m.Underruns++
				}
				break
			}
		}
		if m.target == 0 && m.gain == 0 {
			m.running = false
			return
		}
	}
}
