// Package waveform calcola e codifica il riepilogo della forma d'onda di un
// file audio (min/max per blocco), salvato in Analysis.Waveform e disegnato
// dall'inspector (vedi specs/02-data-model.md#analysis-cache).
package waveform

import (
	"encoding/base64"
	"errors"
	"math"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// MaxBuckets è il numero massimo di blocchi del riepilogo.
const MaxBuckets = 1000

// minBucketFrames: un blocco non è mai più corto di così (file brevi).
const minBucketFrames = 256

// Peaks è il riepilogo: per ogni blocco il minimo e il massimo (−127…127)
// dei campioni, su tutti i canali.
type Peaks struct {
	Min, Max []int8
}

// Len restituisce il numero di blocchi.
func (p Peaks) Len() int { return len(p.Min) }

// ErrStopped indica un calcolo interrotto.
var ErrStopped = errors.New("calcolo interrotto")

// Compute decodifica tutto il file alla sua frequenza e ne calcola il
// riepilogo. stop, se chiuso, interrompe il calcolo.
func Compute(path string, stop <-chan struct{}) (Peaks, error) {
	src, err := decode.Open(path, 0)
	if err != nil {
		return Peaks{}, err
	}
	defer src.Close()

	frames := src.Info().Frames
	if frames <= 0 {
		return Peaks{}, errors.New("file vuoto")
	}
	n := int(min(int64(MaxBuckets), max(frames/minBucketFrames, 1)))
	per := float64(frames) / float64(n)
	lo, hi := make([]float32, n), make([]float32, n)

	buf := make([]float32, 8192*decode.Channels)
	var pos int64
	for {
		select {
		case <-stop:
			return Peaks{}, ErrStopped
		default:
		}
		k, err := src.Read(buf)
		for i := 0; i < k; i++ {
			b := min(int(float64(pos)/per), n-1)
			for ch := range decode.Channels {
				v := buf[i*decode.Channels+ch]
				lo[b], hi[b] = min(lo[b], v), max(hi[b], v)
			}
			pos++
		}
		if err != nil || k == 0 {
			break
		}
	}
	p := Peaks{Min: make([]int8, n), Max: make([]int8, n)}
	for i := range n {
		p.Min[i], p.Max[i] = quant(lo[i]), quant(hi[i])
	}
	return p, nil
}

func quant(v float32) int8 {
	return int8(math.Round(float64(min(max(v, -1), 1)) * 127))
}

// Encode codifica il riepilogo in base64 (coppie min, max).
func (p Peaks) Encode() string {
	b := make([]byte, 0, 2*len(p.Min))
	for i := range p.Min {
		b = append(b, byte(p.Min[i]), byte(p.Max[i]))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// Decode legge un riepilogo codificato con Encode.
func Decode(s string) (Peaks, bool) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) < 2 || len(b)%2 != 0 {
		return Peaks{}, false
	}
	p := Peaks{Min: make([]int8, len(b)/2), Max: make([]int8, len(b)/2)}
	for i := range p.Min {
		p.Min[i], p.Max[i] = int8(b[2*i]), int8(b[2*i+1])
	}
	return p, true
}
