package core

import (
	"errors"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// withPreview collega al nucleo un secondo motore come preascolto.
func withPreview(t *testing.T, c *Core) *engine.Engine {
	t.Helper()
	pe := engine.New(44100) // un'altra frequenza: un altro dispositivo
	c.setPreviewMixer(pe)
	t.Cleanup(func() { c.setPreviewMixer(nil); pe.Close() })
	return pe
}

func renderBoth(eng, pe *engine.Engine, seconds float64) {
	buf := make([]float32, 512*engine.Channels)
	for range int(seconds * 48000 / 512) {
		eng.Render(buf)
		pe.Render(buf)
	}
}

func TestPreviewOffRejects(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 1)
	if err := c.Execute(TogglePreviewCue{ID: ids[0]}); !errors.Is(err, ErrNoPreview) {
		t.Fatalf("senza preascolto: %v", err)
	}
}

func TestPreviewCueIsolated(t *testing.T) {
	c, eng := newTestCore(t)
	pe := withPreview(t, c)
	ids := withChain(t, c, 0) // ids[0] parte insieme a ids[1]
	col := firstCollection(c).ID

	// In sala suona ids[2], che si ferma quando parte un'altra cue.
	_ = c.Execute(ToggleCue{ID: ids[2]})
	if err := c.Execute(TogglePreviewCue{ID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	if !s.PreviewOn || !s.PreviewActive[ids[0]] || s.Active[ids[0]] {
		t.Fatal("la cue suona in cuffia, non in sala")
	}
	if s.Active[ids[1]] || s.PreviewActive[ids[1]] {
		t.Fatal("in cuffia niente concatenazione")
	}
	if !s.Active[ids[2]] {
		t.Fatal("in cuffia niente esclusività")
	}
	if s.Playheads[col] != ids[0] {
		t.Fatal("in cuffia il playhead non si muove")
	}
	live := c.Live()
	n := 0
	for _, a := range live {
		if a.Preview {
			n++
			if a.CueID != ids[0] {
				t.Fatal("voce in cuffia sbagliata")
			}
		}
	}
	if n != 1 {
		t.Fatalf("una voce in cuffia nel pannello, trovate %d", n)
	}

	// La stessa cue può suonare anche in sala.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Follow: ptr(show.FollowNone)}})
	_ = c.Execute(ToggleCue{ID: ids[0]})
	s = c.Snapshot()
	if !s.Active[ids[0]] || !s.PreviewActive[ids[0]] {
		t.Fatal("sala e cuffia insieme")
	}

	// Pausa e stop in cuffia toccano solo la voce in cuffia.
	renderBoth(eng, pe, 0.1)
	if err := c.Execute(PauseCue{ID: ids[0], Preview: true}); err != nil {
		t.Fatal(err)
	}
	renderBoth(eng, pe, 0.05)
	if v, _ := c.prev.voiceStatus(ids[0]); v.State != engine.StatePaused {
		t.Fatal("pausa in cuffia")
	}
	if v, _ := c.play.voiceStatus(ids[0]); v.State == engine.StatePaused {
		t.Fatal("la voce in sala non va in pausa")
	}
	_ = c.Execute(CutCue{ID: ids[0], Preview: true})
	renderBoth(eng, pe, 0.1)
	eventually(t, "stop in cuffia", func() bool { return !c.Snapshot().PreviewActive[ids[0]] })
	if !c.Snapshot().Active[ids[0]] {
		t.Fatal("la voce in sala continua")
	}

	// Toggle: avvia, poi ferma con il fade-out.
	_ = c.Execute(TogglePreviewCue{ID: ids[1]})
	_ = c.Execute(TogglePreviewCue{ID: ids[1]})
	if !c.prev.stopping[ids[1]] {
		t.Fatal("il secondo toggle ferma la voce in cuffia")
	}

	// Stop tutto vale anche per la cuffia.
	_ = c.Execute(TogglePreviewCue{ID: ids[2]})
	_ = c.Execute(CutAll{})
	renderBoth(eng, pe, 0.2)
	eventually(t, "tutto fermo", func() bool {
		s := c.Snapshot()
		return len(s.Active) == 0 && len(s.PreviewActive) == 0
	})
}

func TestAuditionGoesToPreview(t *testing.T) {
	c, eng := newTestCore(t)
	pe := withPreview(t, c)
	ids := addTones(t, c, 1)
	_ = c.Execute(ToggleCue{ID: ids[0]})
	renderBoth(eng, pe, 0.1)
	if err := c.Execute(AuditionCue{ID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	if !s.Active[ids[0]] || !s.PreviewActive[ids[0]] {
		t.Fatal("l'ascolto va in cuffia e non tocca la voce in sala")
	}

	// I/O usano la voce in sala se c'è, altrimenti quella in cuffia.
	_ = c.Execute(CutCue{ID: ids[0]})
	renderBoth(eng, pe, 0.2)
	eventually(t, "sala ferma", func() bool { return !c.Snapshot().Active[ids[0]] })
	if err := c.Execute(SetCuePointHere{ID: ids[0], End: true}); err != nil {
		t.Fatalf("O sulla voce in cuffia: %v", err)
	}
	if q := cue(c, ids[0]); q.End == nil || *q.End <= 0 {
		t.Fatal("fine impostata dalla cuffia")
	}
}

func TestPreviewMixerSwap(t *testing.T) {
	c, _ := newTestCore(t)
	withPreview(t, c)
	ids := addTones(t, c, 1)
	_ = c.Execute(TogglePreviewCue{ID: ids[0]})
	c.setPreviewMixer(nil) // preascolto spento (o dispositivo perso)
	s := c.Snapshot()
	if s.PreviewOn || len(s.PreviewActive) != 0 {
		t.Fatal("spento il preascolto non restano voci in cuffia")
	}
	if err := c.Execute(StopAll{}); err != nil {
		t.Fatal(err)
	}
}
