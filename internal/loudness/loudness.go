// Package loudness misura il loudness integrato (ITU-R BS.1770-4) e il true
// peak di un segnale stereo (vedi specs/06-dynamics-and-leveling.md#loudness-analysis).
//
// La misura riguarda il segnale come lo riproduce l'app: il decoder porta
// tutto in stereo (un file mono finisce su L e R a −3 dB), quindi il loudness
// di un file mono resta quello del canale singolo, e il true peak è quello
// delle due uscite.
package loudness

import (
	"errors"
	"io"
	"math"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

const (
	channels = decode.Channels

	absoluteGate = -70.0 // LUFS
	relativeGate = -10.0 // LU sotto il loudness dei blocchi sopra il gate assoluto
	offset       = -0.691

	segmentSec      = 0.1 // passo dei blocchi (sovrapposizione del 75 %)
	segmentsInBlock = 4   // blocco da 400 ms
)

// biquad è un filtro IIR del secondo ordine (forma diretta I).
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     [channels]float64
}

func (f *biquad) step(ch int, x float64) float64 {
	y := f.b0*x + f.b1*f.x1[ch] + f.b2*f.x2[ch] - f.a1*f.y1[ch] - f.a2*f.y2[ch]
	f.x2[ch], f.x1[ch] = f.x1[ch], x
	f.y2[ch], f.y1[ch] = f.y1[ch], y
	return y
}

// kWeighting restituisce i due stadi del filtro K alla frequenza rate: i
// coefficienti di BS.1770 sono dati a 48 kHz, qui si ricavano dai parametri
// analogici equivalenti (come fa libebur128), così vale per ogni frequenza.
func kWeighting(rate int) (shelf, highpass biquad) {
	fs := float64(rate)

	// Stadio 1: mensola sugli acuti (+4 dB), modello della testa.
	f0, g, q := 1681.974450955533, 3.999843853973347, 0.7071752369554196
	k := math.Tan(math.Pi * f0 / fs)
	vh := math.Pow(10, g/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	shelf = biquad{
		b0: (vh + vb*k/q + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/q + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}

	// Stadio 2: passa-alto (curva RLB).
	f0, q = 38.13547087602444, 0.5003270373238773
	k = math.Tan(math.Pi * f0 / fs)
	a0 = 1 + k/q + k*k
	highpass = biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/q + k*k) / a0}
	return shelf, highpass
}

// Meter accumula un segnale stereo interleaved e ne misura loudness
// integrato e true peak. Non è sicuro per l'uso concorrente.
type Meter struct {
	shelf, hp biquad
	segLen    int                      // frame per segmento da 100 ms
	segPos    int                      // frame nel segmento corrente
	segSum    [channels]float64        // somma dei quadrati nel segmento corrente
	recent    [segmentsInBlock]float64 // energia degli ultimi segmenti (somma sui canali)
	nSeg      int
	blocks    []float64 // potenza media di ogni blocco da 400 ms
	peak      *truePeak
}

// NewMeter crea un misuratore per un segnale stereo a rate Hz.
func NewMeter(rate int) *Meter {
	m := &Meter{segLen: max(int(math.Round(float64(rate)*segmentSec)), 1), peak: newTruePeak(rate)}
	m.shelf, m.hp = kWeighting(rate)
	return m
}

// Write aggiunge campioni stereo interleaved.
func (m *Meter) Write(buf []float32) {
	frames := len(buf) / channels
	for i := range frames {
		for ch := range channels {
			x := float64(buf[i*channels+ch])
			y := m.hp.step(ch, m.shelf.step(ch, x))
			m.segSum[ch] += y * y
		}
		m.segPos++
		if m.segPos == m.segLen {
			m.endSegment()
		}
	}
	m.peak.write(buf[:frames*channels])
}

func (m *Meter) endSegment() {
	e := 0.0
	for ch := range channels {
		e += m.segSum[ch] // peso 1 per L e R
		m.segSum[ch] = 0
	}
	m.segPos = 0
	m.recent[m.nSeg%segmentsInBlock] = e
	m.nSeg++
	if m.nSeg >= segmentsInBlock {
		sum := 0.0
		for _, v := range m.recent {
			sum += v
		}
		m.blocks = append(m.blocks, sum/float64(segmentsInBlock*m.segLen))
	}
}

func lufs(power float64) float64 { return offset + 10*math.Log10(power) }

// Integrated restituisce il loudness integrato in LUFS. ok è falso se non
// c'è nessun blocco sopra i gate (silenzio o segnale più corto di 400 ms).
func (m *Meter) Integrated() (value float64, ok bool) {
	absPower := math.Pow(10, (absoluteGate-offset)/10)
	sum, n := 0.0, 0
	for _, z := range m.blocks {
		if z > absPower {
			sum += z
			n++
		}
	}
	if n == 0 {
		return math.Inf(-1), false
	}
	relPower := math.Pow(10, (lufs(sum/float64(n))+relativeGate-offset)/10)
	sum, n = 0, 0
	for _, z := range m.blocks {
		if z > absPower && z > relPower {
			sum += z
			n++
		}
	}
	if n == 0 {
		return math.Inf(-1), false
	}
	return lufs(sum / float64(n)), true
}

// TruePeak restituisce il true peak in dBTP (−∞ per il silenzio).
func (m *Meter) TruePeak() float64 {
	if m.peak.max <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(m.peak.max)
}

// ---------------------------------------------------------------- file

// Result è il risultato della misura di un file.
type Result struct {
	IntegratedLUFS float64 // −∞ se HasLoudness è falso
	HasLoudness    bool    // falso: silenzio o tratto più corto di 400 ms
	TruePeakDBTP   float64 // −∞ per il silenzio
}

// ErrStopped indica una misura interrotta.
var ErrStopped = errors.New("analisi interrotta")

// MeasureFile misura il tratto start–end (secondi; end ≤ 0 = fine del file)
// di un file audio, decodificato alla sua frequenza. stop, se chiuso,
// interrompe la misura.
func MeasureFile(path string, start, end float64, stop <-chan struct{}) (Result, error) {
	return MeasureFileProcessed(path, start, end, stop, nil)
}

// Processor elabora sul posto un blocco stereo interleaved prima della misura.
type Processor func(buf []float32)

// MeasureFileProcessed è come MeasureFile, ma prima di misurare passa il
// segnale a un'elaborazione creata da newProc per la frequenza del file (per
// esempio guadagno e compressore). newProc nil = nessuna elaborazione.
func MeasureFileProcessed(path string, start, end float64, stop <-chan struct{}, newProc func(rate int) Processor) (Result, error) {
	src, err := decode.Open(path, 0)
	if err != nil {
		return Result{}, err
	}
	defer src.Close()
	rate := src.Info().SampleRate
	if rate <= 0 {
		return Result{}, errors.New("frequenza del file sconosciuta")
	}
	if start > 0 {
		if err := src.SeekFrame(int64(start * float64(rate))); err != nil {
			return Result{}, err
		}
	}
	left := int64(-1) // frame da leggere (−1 = fino in fondo)
	if end > 0 {
		left = max(int64((end-start)*float64(rate)), 0)
	}

	m := NewMeter(rate)
	var proc Processor
	if newProc != nil {
		proc = newProc(rate)
	}
	buf := make([]float32, 8192*channels)
	for left != 0 {
		select {
		case <-stop:
			return Result{}, ErrStopped
		default:
		}
		want := len(buf) / channels
		if left > 0 && int64(want) > left {
			want = int(left)
		}
		n, err := src.Read(buf[:want*channels])
		if n > 0 {
			if proc != nil {
				proc(buf[:n*channels])
			}
			m.Write(buf[:n*channels])
			if left > 0 {
				left -= int64(n)
			}
		}
		if errors.Is(err, io.EOF) || (err == nil && n == 0) {
			break
		}
		if err != nil {
			return Result{}, err
		}
	}
	r := Result{TruePeakDBTP: m.TruePeak()}
	r.IntegratedLUFS, r.HasLoudness = m.Integrated()
	return r, nil
}
