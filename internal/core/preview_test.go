package core

import (
	"errors"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// withPreview connects a second engine to the core as the preview.
func withPreview(t *testing.T, c *Core) *engine.Engine {
	t.Helper()
	pe := engine.New(44100) // another sample rate: another device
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
		t.Fatalf("without preview: %v", err)
	}
}

func TestPreviewCueIsolated(t *testing.T) {
	c, eng := newTestCore(t)
	pe := withPreview(t, c)
	ids := withChain(t, c, 0) // ids[0] starts together with ids[1]
	col := firstCollection(c).ID

	// In the room ids[2] plays, which stops when another cue starts.
	_ = c.Execute(ToggleCue{ID: ids[2]})
	if err := c.Execute(TogglePreviewCue{ID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	if !s.PreviewOn || !s.PreviewActive[ids[0]] || s.Active[ids[0]] {
		t.Fatal("the cue plays in phones, not in the room")
	}
	if s.Active[ids[1]] || s.PreviewActive[ids[1]] {
		t.Fatal("no chaining in phones")
	}
	if !s.Active[ids[2]] {
		t.Fatal("no exclusivity in phones")
	}
	if s.Playheads[col] != ids[0] {
		t.Fatal("in phones the playhead does not move")
	}
	live := c.Live()
	n := 0
	for _, a := range live {
		if a.Preview {
			n++
			if a.CueID != ids[0] {
				t.Fatal("wrong phones voice")
			}
		}
	}
	if n != 1 {
		t.Fatalf("one phones voice in the panel, found %d", n)
	}

	// The same cue can also play in the room.
	_ = c.Execute(UpdateCues{IDs: ids[:1], Fields: CueFields{Follow: ptr(show.FollowNone)}})
	_ = c.Execute(ToggleCue{ID: ids[0]})
	s = c.Snapshot()
	if !s.Active[ids[0]] || !s.PreviewActive[ids[0]] {
		t.Fatal("room and phones together")
	}

	// Pause and stop in phones only touch the phones voice.
	renderBoth(eng, pe, 0.1)
	if err := c.Execute(PauseCue{ID: ids[0], Preview: true}); err != nil {
		t.Fatal(err)
	}
	renderBoth(eng, pe, 0.05)
	if v, _ := c.prev.voiceStatus(ids[0]); v.State != engine.StatePaused {
		t.Fatal("pause in phones")
	}
	if v, _ := c.play.voiceStatus(ids[0]); v.State == engine.StatePaused {
		t.Fatal("the room voice does not pause")
	}
	_ = c.Execute(CutCue{ID: ids[0], Preview: true})
	renderBoth(eng, pe, 0.1)
	eventually(t, "stop in phones", func() bool { return !c.Snapshot().PreviewActive[ids[0]] })
	if !c.Snapshot().Active[ids[0]] {
		t.Fatal("the room voice continues")
	}

	// Toggle: start, then stop with the fade-out.
	_ = c.Execute(TogglePreviewCue{ID: ids[1]})
	_ = c.Execute(TogglePreviewCue{ID: ids[1]})
	if !c.prev.stopping[ids[1]] {
		t.Fatal("the second toggle stops the phones voice")
	}

	// Stop all applies to phones too.
	_ = c.Execute(TogglePreviewCue{ID: ids[2]})
	_ = c.Execute(CutAll{})
	renderBoth(eng, pe, 0.2)
	eventually(t, "everything stopped", func() bool {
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
		t.Fatal("listening goes to phones and does not touch the room voice")
	}

	// I/O use the room voice if there is one, otherwise the phones one.
	_ = c.Execute(CutCue{ID: ids[0]})
	renderBoth(eng, pe, 0.2)
	eventually(t, "room stopped", func() bool { return !c.Snapshot().Active[ids[0]] })
	if err := c.Execute(SetCuePointHere{ID: ids[0], End: true}); err != nil {
		t.Fatalf("O on the phones voice: %v", err)
	}
	if q := cue(c, ids[0]); q.End == nil || *q.End <= 0 {
		t.Fatal("end set from phones")
	}
}

func TestPreviewMixerSwap(t *testing.T) {
	c, _ := newTestCore(t)
	withPreview(t, c)
	ids := addTones(t, c, 1)
	_ = c.Execute(TogglePreviewCue{ID: ids[0]})
	c.setPreviewMixer(nil) // preview off (or device lost)
	s := c.Snapshot()
	if s.PreviewOn || len(s.PreviewActive) != 0 {
		t.Fatal("with the preview off no phones voices remain")
	}
	if err := c.Execute(StopAll{}); err != nil {
		t.Fatal(err)
	}
}
