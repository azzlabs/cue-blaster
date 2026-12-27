// Package waveform computes and encodes the waveform summary of an
// audio file (min/max per block), saved in Analysis.Waveform and drawn
// by the inspector (see specs/02-data-model.md#analysis-cache).
package waveform

import (
	"encoding/base64"
	"errors"
	"math"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// MaxBuckets is the maximum number of blocks in the summary.
const MaxBuckets = 1000

// minBucketFrames: a block is never shorter than this (short files).
const minBucketFrames = 256

// Peaks is the summary: for each block the minimum and maximum (−127…127)
// of the samples, across all channels.
type Peaks struct {
	Min, Max []int8
}

// Len returns the number of blocks.
func (p Peaks) Len() int { return len(p.Min) }

// ErrStopped reports an interrupted computation.
var ErrStopped = errors.New("calcolo interrotto")

// Compute decodes the whole file at its sample rate and computes its
// summary. stop, if closed, interrupts the computation.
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

// Encode encodes the summary in base64 (min, max pairs).
func (p Peaks) Encode() string {
	b := make([]byte, 0, 2*len(p.Min))
	for i := range p.Min {
		b = append(b, byte(p.Min[i]), byte(p.Max[i]))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// Decode reads a summary encoded with Encode.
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
