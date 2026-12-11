package engine

import "math"

// Monitor legge una presa e ne somma l'audio a un'altra uscita, con un clock
// diverso (vedi specs/03-motore-audio.md#sala-in-cuffia). Tiene il ring
// buffer intorno a un riempimento obiettivo con un ricampionamento lineare
// il cui rapporto viene corretto (entro ±0,5 %) sul riempimento medio. Se il
// buffer si svuota o trabocca riparte dall'obiettivo con una breve
// dissolvenza. Mix va chiamato da un solo thread (quello audio dell'uscita).
type Monitor struct {
	tap  *Tap
	rate int // frequenza dell'uscita che legge

	srcRate int
	running bool
	fill    float64 // riempimento medio (frame)
	ratio   float64 // correzione corrente (1 = nessuna)
	frac    float64
	a, b    [Channels]float32
	gain    float64
	target  float64 // guadagno verso cui va gain (0 o 1)

	// Statistiche (solo per test e diagnostica, lette dallo stesso thread o a
	// monitor fermo).
	Underruns int
	Resets    int
}

// Parametri del monitor.
const (
	monitorTargetSeconds = 0.040
	monitorMaxCorrection = 0.005
	monitorGain          = 0.01  // correzione per errore relativo di riempimento
	monitorSmoothing     = 0.02  // peso di ogni lettura nella media del riempimento
	monitorFadeSeconds   = 0.010 // dissolvenza di avvio e arresto
)

// NewMonitor crea un monitor sulla presa t per un'uscita a rate Hz e accende
// la presa.
func NewMonitor(t *Tap, rate int) *Monitor {
	t.SetActive(true)
	return &Monitor{tap: t, rate: rate, ratio: 1}
}

// Close spegne la presa.
func (m *Monitor) Close() { m.tap.SetActive(false) }

// targetFrames è il riempimento obiettivo in frame della sorgente: almeno
// 40 ms, ma abbastanza da coprire un blocco dello scrittore e uno del lettore.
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

// Mix somma a buf (interleaved, Channels canali) l'audio della presa.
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
				// Buffer vuoto: si tiene l'ultimo valore sfumando, poi si
				// riparte quando torna all'obiettivo.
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
