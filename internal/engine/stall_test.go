package engine

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// emptySource restituisce sempre 0 frame senza errore (decoder bloccato).
type emptySource struct{ memSource }

func (*emptySource) Read([]float32) (int, error) { return 0, nil }

// La preparazione di una sorgente che non avanza deve fallire, non girare
// all'infinito (con il nucleo bloccato, l'app si fermava).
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

// hangSource dà i primi frame (il preroll) e poi si blocca dentro Read, come
// un decoder che si pianta su un tratto rovinato.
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

// Una voce senza dati per StallSeconds finisce con ErrStalled invece di
// restare muta e appesa.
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
	// Preroll (3 s), poi più di StallSeconds senza dati.
	render(e, int((PrerollSeconds+StallSeconds+1)*testRate))
	ev := waitEvent(t, e, EventEnded, id)
	if ev.Reason != EndError || !errors.Is(ev.Err, ErrStalled) {
		t.Fatalf("fine %v %v, attesa EndError ErrStalled", ev.Reason, ev.Err)
	}
}
