package loudness

import (
	"errors"
	"math"
	"path/filepath"
	"testing"
)

// EBU Tech 3341 signals (generated here): 1 kHz sine waves, equal on L and R,
// at levels in dBFS (peak) for a given number of seconds.
type part struct {
	dbfs, seconds float64
}

func sine(rate int, parts []part, freq, phase float64) []float32 {
	total := 0
	for _, p := range parts {
		total += int(p.seconds * float64(rate))
	}
	out := make([]float32, 0, total*channels)
	n := 0
	for _, p := range parts {
		a := math.Pow(10, p.dbfs/20)
		for range int(p.seconds * float64(rate)) {
			v := float32(a * math.Sin(2*math.Pi*freq*float64(n)/float64(rate)+phase))
			out = append(out, v, v)
			n++
		}
	}
	return out
}

func measure(rate int, buf []float32) *Meter {
	m := NewMeter(rate)
	for len(buf) > 0 { // in irregular pieces, as from the decoder
		k := min(len(buf), 2*1237)
		m.Write(buf[:k])
		buf = buf[k:]
	}
	return m
}

func TestTech3341Integrated(t *testing.T) {
	cases := []struct {
		name  string
		parts []part
		want  float64
	}{
		{"1: −23 dBFS", []part{{-23, 20}}, -23},
		{"2: −33 dBFS", []part{{-33, 20}}, -33},
		{"3: gate relativo", []part{{-36, 10}, {-23, 60}, {-36, 10}}, -23},
		{"4: gate assoluto", []part{{-72, 10}, {-36, 10}, {-23, 60}, {-36, 10}, {-72, 10}}, -23},
		{"5: tre livelli", []part{{-26, 20}, {-20, 20.1}, {-26, 20}}, -23},
	}
	for _, rate := range []int{44100, 48000, 96000} {
		for _, c := range cases {
			m := measure(rate, sine(rate, c.parts, 1000, 0))
			got, ok := m.Integrated()
			if !ok || math.Abs(got-c.want) > 0.1 {
				t.Errorf("%d Hz, test %s: %.2f LUFS (atteso %.1f)", rate, c.name, got, c.want)
			}
		}
	}
}

func TestSilenceAndShort(t *testing.T) {
	m := measure(48000, make([]float32, 48000*2*3))
	if _, ok := m.Integrated(); ok {
		t.Fatal("il silenzio non ha loudness")
	}
	if !math.IsInf(m.TruePeak(), -1) {
		t.Fatal("true peak del silenzio")
	}
	m = measure(48000, sine(48000, []part{{-20, 0.3}}, 1000, 0))
	if _, ok := m.Integrated(); ok {
		t.Fatal("meno di 400 ms: nessun blocco")
	}
}

func TestTruePeak(t *testing.T) {
	// At fs/4 with a 45° phase the samples sit at 0.707 of the peak: the sample peak
	// is off by 3 dB, the true peak is not.
	for _, rate := range []int{44100, 48000} {
		buf := sine(rate, []part{{-6, 1}}, float64(rate)/4, math.Pi/4)
		sp := 0.0
		for _, v := range buf {
			sp = max(sp, math.Abs(float64(v)))
		}
		if db := 20 * math.Log10(sp); math.Abs(db+9.01) > 0.05 {
			t.Fatalf("sample peak %.2f", db)
		}
		if tp := measure(rate, buf).TruePeak(); math.Abs(tp+6) > 0.2 {
			t.Errorf("%d Hz: true peak %.2f dBTP (atteso −6)", rate, tp)
		}
	}
	// At low frequency true peak = peak.
	if tp := measure(48000, sine(48000, []part{{-1, 1}}, 997, 0)).TruePeak(); math.Abs(tp+1) > 0.05 {
		t.Errorf("997 Hz: %.2f", tp)
	}
	// 96 kHz (2×) and 192 kHz (no oversampling).
	for _, rate := range []int{96000, 192000} {
		if tp := measure(rate, sine(rate, []part{{-3, 1}}, 5000, 0.3)).TruePeak(); math.Abs(tp+3) > 0.2 {
			t.Errorf("%d Hz: %.2f", rate, tp)
		}
	}
}

func TestMeasureFile(t *testing.T) {
	td := filepath.Join("..", "..", "testdata")
	full, err := MeasureFile(filepath.Join(td, "tone-48k-stereo.wav"), 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !full.HasLoudness || full.TruePeakDBTP > 0 {
		t.Fatalf("misura: %+v", full)
	}
	// Mono: the decoder brings it to L and R at −3 dB, the loudness stays that
	// of the single channel. It is enough that the measurement is sensible.
	mono, err := MeasureFile(filepath.Join(td, "tone-48k-mono.wav"), 0, 0, nil)
	if err != nil || !mono.HasLoudness {
		t.Fatalf("mono: %+v %v", mono, err)
	}
	// A stretch shorter than 400 ms has no loudness.
	short, err := MeasureFile(filepath.Join(td, "tone-48k-stereo.wav"), 0.1, 0.3, nil)
	if err != nil || short.HasLoudness {
		t.Fatalf("tratto corto: %+v %v", short, err)
	}
	stop := make(chan struct{})
	close(stop)
	if _, err := MeasureFile(filepath.Join(td, "tone-48k-stereo.wav"), 0, 0, stop); !errors.Is(err, ErrStopped) {
		t.Fatalf("interruzione: %v", err)
	}
	// Reference values measured with ffmpeg (ebur128 filter).
	for f, want := range map[string]float64{
		"tone-48k-stereo.wav": -21.8, "tone-48k-mono.wav": -21.8, "tone-44k-stereo.flac": -21.8,
		"tone-44k-stereo.mp3": -22.2, "tone-48k-stereo.ogg": -21.7,
	} {
		r, err := MeasureFile(filepath.Join(td, f), 0, 0, nil)
		if err != nil || !r.HasLoudness || math.Abs(r.IntegratedLUFS-want) > 0.15 {
			t.Errorf("%s: %+v %v (atteso %.1f)", f, r, err, want)
		}
	}
}
