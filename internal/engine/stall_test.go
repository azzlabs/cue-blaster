package engine

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// emptySource always returns 0 frames without error (stuck decoder).
type emptySource struct{ memSource }

func (*emptySource) Read([]float32) (int, error) { return 0, nil }

// Preparing a source that does not advance must fail, not loop
// forever (with the core blocked, the app froze).
func TestPrepareStuckSourceFails(t *testing.T) {
	e := newTestEngine(t)
	done := make(chan error, 1)
	go func() {
		_, err := e.PrepareSource(func() (decode.Source, error) {
			return &emptySource{memSource{n: 10 * testRate}}, nil
		}, 0, -1)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, decode.ErrCorrupt) {
			t.Fatalf("atteso ErrCorrupt, avuto %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("la preparazione non torna")
	}
}

// hangSource gives the first frames (the preroll) and then blocks inside Read, like
// a decoder that gets stuck on a corrupted stretch.
type hangSource struct {
	memSource
	after   int64
	release chan struct{}
}

func (h *hangSource) Read(dst []float32) (int, error) {
	if h.pos >= h.after {
		<-h.release
		return 0, io.EOF
	}
	return h.memSource.Read(dst[:min(len(dst), int(h.after-h.pos)*Channels)])
}

// A voice without data for StallSeconds ends with ErrStalled instead of
// staying silent and hanging.
func TestStalledVoiceEndsWithError(t *testing.T) {
	e := newTestEngine(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	preroll := int64(PrerollSeconds * testRate)
	open := func() (decode.Source, error) {
		return &hangSource{memSource: memSource{n: 60 * testRate, val: constant(0.5)}, after: preroll, release: release}, nil
	}
	c, err := e.PrepareSource(open, 0, -1)
	if err != nil {
		t.Fatal(err)
	}
	id := start(t, e, c, VoiceParams{})
	// Preroll (3 s), then more than StallSeconds without data.
	render(e, int((PrerollSeconds+StallSeconds+1)*testRate))
	ev := waitEvent(t, e, EventEnded, id)
	if ev.Reason != EndError || !errors.Is(ev.Err, ErrStalled) {
		t.Fatalf("fine %v %v, attesa EndError ErrStalled", ev.Reason, ev.Err)
	}
}
