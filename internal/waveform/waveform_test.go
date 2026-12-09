package waveform

import (
	"math"
	"testing"
)

func TestComputeTone(t *testing.T) {
	for _, f := range []string{"tone-48k-stereo.wav", "tone-44k-stereo.flac", "tone-44k-stereo.mp3", "tone-48k-stereo.ogg"} {
		p, err := Compute("../../testdata/"+f, nil)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if p.Len() < 100 || p.Len() > MaxBuckets {
			t.Fatalf("%s: %d blocchi", f, p.Len())
		}
		// Tono a 0.0884 di picco: ogni blocco interno ≈ ±11.
		mid := p.Len() / 2
		if math.Abs(float64(p.Max[mid])-11) > 1.5 || math.Abs(float64(p.Min[mid])+11) > 1.5 {
			t.Fatalf("%s: blocco centrale %d..%d", f, p.Min[mid], p.Max[mid])
		}
	}
}

func TestEncodeDecode(t *testing.T) {
	p := Peaks{Min: []int8{-127, -3, 0}, Max: []int8{127, 5, 0}}
	q, ok := Decode(p.Encode())
	if !ok || q.Len() != 3 || q.Min[0] != -127 || q.Max[1] != 5 {
		t.Fatalf("decodifica: %+v", q)
	}
	if _, ok := Decode("!!"); ok {
		t.Fatal("stringa non valida accettata")
	}
}
