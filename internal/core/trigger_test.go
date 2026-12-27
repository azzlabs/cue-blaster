package core

import (
	"errors"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

func setMode(t *testing.T, c *Core, id, mode string) {
	t.Helper()
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{TriggerMode: &mode}}); err != nil {
		t.Fatal(err)
	}
}

func TestTriggerFields(t *testing.T) {
	c, _ := newTestCore(t)
	ids := addTones(t, c, 1)
	trig := show.MIDITrigger{Type: show.MIDINote, Channel: 1, Number: 60}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{MIDITrigger: &trig}}); err != nil {
		t.Fatal(err)
	}
	if q := cue(c, ids[0]); q.MIDITrigger() == nil || *q.MIDITrigger() != trig || q.Mode() != show.TriggerRestart {
		t.Fatal("trigger set, default behavior")
	}
	bad := show.MIDITrigger{Type: "x", Number: 200}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{MIDITrigger: &bad}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid trigger rejected")
	}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{TriggerMode: ptr("nope")}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid behavior rejected")
	}
	setMode(t, c, ids[0], show.TriggerHold)
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{ClearTrigger: true}})
	if cue(c, ids[0]).Trigger != nil {
		t.Fatal("trigger removed")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[0]).MIDITrigger() == nil {
		t.Fatal("undo restores the trigger")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[0]).Mode() != show.TriggerRestart {
		t.Fatal("undo restores the behavior")
	}
}

func TestTriggerModes(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addTones(t, c, 3)
	col := firstCollection(c).ID
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{FadeOut: ptr(0.0)}})
	setMode(t, c, ids[1], show.TriggerToggle)
	setMode(t, c, ids[2], show.TriggerHold)

	// restart: restarts, without moving the playhead.
	_ = c.Execute(TriggerCues{IDs: ids[:1]})
	render(eng, 0.2)
	first := c.play.cueVoice[ids[0]]
	_ = c.Execute(TriggerCues{IDs: ids[:1]})
	if c.play.cueVoice[ids[0]] == first {
		t.Fatal("restart: new voice")
	}
	_ = c.Execute(TriggerCues{IDs: ids[:1], Release: true})
	if !c.Snapshot().Active[ids[0]] || c.Snapshot().Playheads[col] != ids[0] {
		t.Fatal("the release does not stop; the playhead stays")
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.1)

	// toggle: starts, then stops.
	_ = c.Execute(TriggerCues{IDs: ids[1:2]})
	if !c.Snapshot().Active[ids[1]] {
		t.Fatal("toggle starts")
	}
	_ = c.Execute(TriggerCues{IDs: ids[1:2]})
	if !c.play.stopping[ids[1]] {
		t.Fatal("toggle stops")
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.1)
	eventually(t, "stopped", func() bool { return len(c.Snapshot().Active) == 0 })

	// hold: the release stops the voice of the press...
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	render(eng, 0.1)
	_ = c.Execute(TriggerCues{IDs: ids[2:], Release: true})
	if !c.play.stopping[ids[2]] {
		t.Fatal("hold: the release stops")
	}
	render(eng, 0.2)
	eventually(t, "stopped", func() bool { return !c.Snapshot().Active[ids[2]] })
	// ...but not a voice started by something else in the meantime.
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	_ = c.Execute(StartCue{ID: ids[2]}) // restart from OSC (or GO)
	_ = c.Execute(TriggerCues{IDs: ids[2:], Release: true})
	if c.play.stopping[ids[2]] || !c.Snapshot().Active[ids[2]] {
		t.Fatal("hold: the release does not stop a voice restarted by something else")
	}
}

func TestSharedTriggerIsOneLaunch(t *testing.T) {
	c, eng := newTestCore(t)
	ids := addTones(t, c, 3)
	// All of them stop when another starts (default for new cues).
	_ = c.Execute(TriggerCues{IDs: ids[:2]})
	render(eng, 0.1)
	s := c.Snapshot()
	if !s.Active[ids[0]] || !s.Active[ids[1]] {
		t.Fatal("same trigger: they start together without stopping each other")
	}
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	if !c.play.stopping[ids[0]] || !c.play.stopping[ids[1]] {
		t.Fatal("another trigger is another launch")
	}
}
