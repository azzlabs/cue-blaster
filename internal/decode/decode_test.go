package decode

import (
	"errors"
	"io"
	"math"
	"path/filepath"
	"testing"
)

const td = "../../testdata"

// readAll legge tutta la sorgente a blocchi di 1000 frame.
func readAll(t *testing.T, s Source) []float32 {
	t.Helper()
	var out []float32
	buf := make([]float32, 1000*Channels)
	for {
		n, err := s.Read(buf)
		out = append(out, buf[:n*Channels]...)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func peakAndRMS(x []float32) (peak, rms float64) {
	var sum float64
	for _, v := range x {
		a := math.Abs(float64(v))
		peak = math.Max(peak, a)
		sum += a * a
	}
	return peak, math.Sqrt(sum / float64(len(x)))
}

func TestDecodeFormats(t *testing.T) {
	// I file di prova sono 1 s di sinusoide a 440 Hz con ampiezza 1/8 (−18 dBFS).
	// ffmpeg, convertendo il generatore mono in stereo, applica già −3 dB per
	// canale; il file mono lo riceve dal nostro decoder: in uscita tutti valgono
	// 0,125·monoGain.
	cases := []struct {
		file     string
		format   Format
		rate     int
		channels int
		lossy    bool
	}{
		{"tone-48k-stereo.wav", WAV, 48000, 2, false},
		{"tone-48k-mono.wav", WAV, 48000, 1, false},
		{"tone-44k-stereo.flac", FLAC, 44100, 2, false},
		{"tone-44k-stereo.mp3", MP3, 44100, 2, true},
		{"tone-48k-stereo.ogg", Vorbis, 48000, 2, true},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			s, err := Open(filepath.Join(td, c.file), 48000)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			info := s.Info()
			if info.Format != c.format || info.SampleRate != c.rate || info.Channels != c.channels {
				t.Fatalf("info = %+v", info)
			}
			// Durata ~1 s (gli MP3 hanno qualche frame di padding).
			if d := info.Duration(); d < 0.99 || d > 1.1 {
				t.Fatalf("durata %.3f s", d)
			}
			if l := s.Len(); l < 47500 || l > 52800 {
				t.Fatalf("Len alla frequenza di uscita = %d", l)
			}

			pcm := readAll(t, s)
			frames := len(pcm) / Channels
			if math.Abs(float64(frames)-float64(s.Len())) > 1200 {
				t.Fatalf("frame letti %d, Len %d", frames, s.Len())
			}
			want := 0.125 * monoGain
			// Ignora gli estremi (ricampionamento e padding dei codec).
			q := frames / 4 * Channels
			mid := pcm[q : len(pcm)-q]
			peak, rms := peakAndRMS(mid)
			tol := 0.01
			if c.lossy {
				tol = 0.02
			}
			if math.Abs(peak-want) > tol {
				t.Errorf("picco %.4f, voglio %.4f", peak, want)
			}
			if math.Abs(rms-want/math.Sqrt2) > tol {
				t.Errorf("rms %.4f, voglio %.4f", rms, want/math.Sqrt2)
			}
			// L e R uguali (sorgenti mono o stereo identiche).
			for i := 0; i < len(mid); i += 2 {
				if math.Abs(float64(mid[i]-mid[i+1])) > 1e-3 {
					t.Fatalf("L≠R al frame %d", i/2)
				}
			}
		})
	}
}

func TestSeek(t *testing.T) {
	for _, f := range []string{"tone-48k-stereo.wav", "tone-44k-stereo.flac", "tone-44k-stereo.mp3", "tone-48k-stereo.ogg"} {
		t.Run(f, func(t *testing.T) {
			s, err := Open(filepath.Join(td, f), 48000)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			total := len(readAll(t, s)) / Channels
			if err := s.SeekFrame(24000); err != nil {
				t.Fatal(err)
			}
			rest := len(readAll(t, s)) / Channels
			if math.Abs(float64(rest-(total-24000))) > 1200 {
				t.Fatalf("dopo il seek a metà: %d frame, attesi ~%d", rest, total-24000)
			}
		})
	}
}

func TestUnsupported(t *testing.T) {
	if _, err := Open(filepath.Join(td, "not-audio.mp3"), 48000); err == nil {
		t.Fatal("un file non audio deve dare errore")
	}
	if _, err := Open(filepath.Join(td, "non-esiste.wav"), 48000); err == nil {
		t.Fatal("un file inesistente deve dare errore")
	}
}

func TestSniff(t *testing.T) {
	cases := map[string]Format{
		"RIFF\x00\x00\x00\x00WAVE": WAV,
		"fLaC":                     FLAC,
		"OggS":                     Vorbis,
		"ID3\x04":                  MP3,
		"\xFF\xFB\x90\x00":         MP3,
	}
	for head, want := range cases {
		if got, ok := Sniff([]byte(head)); !ok || got != want {
			t.Errorf("Sniff(%q) = %v %v, voglio %v", head, got, ok, want)
		}
	}
	if _, ok := Sniff([]byte("ciao")); ok {
		t.Error("testo riconosciuto come audio")
	}
}
