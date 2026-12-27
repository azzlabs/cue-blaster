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

// A corrupted WAV header made beep's decoder panic
// (makeslice: len out of range), and a panic in a goroutine brings down
// the app: now it is an ErrCorrupt error.
func TestCorruptHeaderIsAnError(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(td, "tone-48k-stereo.wav"))
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(55)) // same corruption found while trying damaged files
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

// stuckStreamer never gives frames, nor an error, nor an end.
type stuckStreamer struct{}

func (stuckStreamer) Stream([][2]float64) (int, bool) { return 0, true }
func (stuckStreamer) Err() error                      { return nil }
func (stuckStreamer) Len() int                        { return 48000 }
func (stuckStreamer) Position() int                   { return 0 }
func (stuckStreamer) Seek(int) error                  { return nil }
func (stuckStreamer) Close() error                    { return nil }

// panicStreamer panics halfway through a read, like go-mp3 on corrupted data.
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
