package decode

import (
	"bytes"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/gopxl/beep/v2"
)

type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }

// Un'intestazione WAV rovinata faceva andare in panic il decoder di beep
// (makeslice: len out of range), e un panic in una goroutine fa cadere
// l'app: ora è un errore ErrCorrupt.
func TestCorruptHeaderIsAnError(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(td, "tone-48k-stereo.wav"))
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(55)) // stessa rovina trovata provando file danneggiati
	for range 6 {
		data[r.Intn(200)] = byte(r.Intn(256))
	}
	src, err := OpenReader(memFile{bytes.NewReader(data)}, WAV, 48000)
	if err == nil {
		src.Close()
		t.Fatal("atteso un errore")
	}
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("atteso ErrCorrupt, avuto %v", err)
	}
}

// stuckStreamer non dà mai frame, né errore, né fine.
type stuckStreamer struct{}

func (stuckStreamer) Stream([][2]float64) (int, bool) { return 0, true }
func (stuckStreamer) Err() error                      { return nil }
func (stuckStreamer) Len() int                        { return 48000 }
func (stuckStreamer) Position() int                   { return 0 }
func (stuckStreamer) Seek(int) error                  { return nil }
func (stuckStreamer) Close() error                    { return nil }

// panicStreamer va in panic a metà lettura, come go-mp3 su dati rovinati.
type panicStreamer struct{ stuckStreamer }

func (panicStreamer) Stream([][2]float64) (int, bool) { panic("index out of range") }

func TestStuckOrPanickingDecoderIsAnError(t *testing.T) {
	for name, dec := range map[string]beep.StreamSeekCloser{"bloccato": stuckStreamer{}, "panic": panicStreamer{}} {
		s := &beepSource{dec: dec, srcRate: 48000, outRate: 48000, gain: 1, info: Info{SampleRate: 48000, Frames: 48000}}
		s.resetStream()
		n, err := s.Read(make([]float32, 1024))
		if n != 0 || !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: n=%d err=%v, atteso ErrCorrupt", name, n, err)
		}
	}
}
