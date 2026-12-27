// Package loudness measures the integrated loudness (ITU-R BS.1770-4) and the true
// peak of a stereo signal (see specs/06-dynamics-and-leveling.md#loudness-analysis).
//
// The measurement concerns the signal as the app plays it: the decoder brings
// everything to stereo (a mono file ends up on L and R at −3 dB), so the loudness
// of a mono file stays that of the single channel, and the true peak is that
// of the two outputs.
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
	relativeGate = -10.0 // LU below the loudness of the blocks above the absolute gate
	offset       = -0.691

	segmentSec      = 0.1 // block step (75 % overlap)
	segmentsInBlock = 4   // 400 ms block
)

// biquad is a second-order IIR filter (direct form I).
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

// kWeighting returns the two stages of the K filter at sample rate rate: the
// BS.1770 coefficients are given at 48 kHz, here they are derived from the equivalent
// analog parameters (as libebur128 does), so it works at any sample rate.
func kWeighting(rate int) (shelf, highpass biquad) {
	fs := float64(rate)

	// Stage 1: high shelf (+4 dB), head model.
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

	// Stage 2: high-pass (RLB curve).
	f0, q = 38.13547087602444, 0.5003270373238773
	k = math.Tan(math.Pi * f0 / fs)
	a0 = 1 + k/q + k*k
	highpass = biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/q + k*k) / a0}
	return shelf, highpass
}

// Meter accumulates an interleaved stereo signal and measures its integrated
// loudness and true peak. It is not safe for concurrent use.
type Meter struct {
	shelf, hp biquad
	segLen    int                      // frames per 100 ms segment
	segPos    int                      // frames in the current segment
	segSum    [channels]float64        // sum of squares in the current segment
	recent    [segmentsInBlock]float64 // energy of the last segments (sum over the channels)
	nSeg      int
	blocks    []float64 // mean power of each 400 ms block
	peak      *truePeak
}

// NewMeter creates a meter for a stereo signal at rate Hz.
func NewMeter(rate int) *Meter {
	m := &Meter{segLen: max(int(math.Round(float64(rate)*segmentSec)), 1), peak: newTruePeak(rate)}
	m.shelf, m.hp = kWeighting(rate)
	return m
}

// Write adds interleaved stereo samples.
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
		e += m.segSum[ch] // weight 1 for L and R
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

// Integrated returns the integrated loudness in LUFS. ok is false if there
// is no block above the gates (silence or a signal shorter than 400 ms).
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

// TruePeak returns the true peak in dBTP (−∞ for silence).
func (m *Meter) TruePeak() float64 {
	if m.peak.max <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(m.peak.max)
}

// ---------------------------------------------------------------- file

// Result is the result of measuring a file.
type Result struct {
	IntegratedLUFS float64 // −∞ if HasLoudness is false
	HasLoudness    bool    // false: silence or a stretch shorter than 400 ms
	TruePeakDBTP   float64 // −∞ for silence
}

// ErrStopped reports an interrupted measurement.
var ErrStopped = errors.New("analisi interrotta")

// MeasureFile measures the start–end stretch (seconds; end ≤ 0 = end of file)
// of an audio file, decoded at its sample rate. stop, if closed,
// interrupts the measurement.
func MeasureFile(path string, start, end float64, stop <-chan struct{}) (Result, error) {
	return MeasureFileProcessed(path, start, end, stop, nil)
}

// Processor processes an interleaved stereo block in place before measuring.
type Processor func(buf []float32)

// MeasureFileProcessed is like MeasureFile, but before measuring it passes the
// signal through a processing created by newProc for the file's sample rate (for
// example gain and compressor). newProc nil = no processing.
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
	left := int64(-1) // frames to read (−1 = to the end)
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
