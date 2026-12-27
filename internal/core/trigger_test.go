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
		t.Fatal("trigger impostato, comportamento di default")
	}
	bad := show.MIDITrigger{Type: "x", Number: 200}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{MIDITrigger: &bad}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("trigger non valido rifiutato")
	}
	if err := c.Execute(UpdateCues{IDs: ids, Fields: CueFields{TriggerMode: ptr("boh")}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("comportamento non valido rifiutato")
	}
	setMode(t, c, ids[0], show.TriggerHold)
	_ = c.Execute(UpdateCues{IDs: ids, Fields: CueFields{ClearTrigger: true}})
	if cue(c, ids[0]).Trigger != nil {
		t.Fatal("trigger tolto")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[0]).MIDITrigger() == nil {
		t.Fatal("annulla rimette il trigger")
	}
	_ = c.Execute(Undo{})
	if cue(c, ids[0]).Mode() != show.TriggerRestart {
		t.Fatal("annulla rimette il comportamento")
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
		t.Fatal("restart: nuova voce")
	}
	_ = c.Execute(TriggerCues{IDs: ids[:1], Release: true})
	if !c.Snapshot().Active[ids[0]] || c.Snapshot().Playheads[col] != ids[0] {
		t.Fatal("il rilascio non ferma; il playhead resta")
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.1)

	// toggle: starts, then stops.
	_ = c.Execute(TriggerCues{IDs: ids[1:2]})
	if !c.Snapshot().Active[ids[1]] {
		t.Fatal("toggle avvia")
	}
	_ = c.Execute(TriggerCues{IDs: ids[1:2]})
	if !c.play.stopping[ids[1]] {
		t.Fatal("toggle ferma")
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.1)
	eventually(t, "fermo", func() bool { return len(c.Snapshot().Active) == 0 })

	// hold: the release stops the voice of the press...
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	render(eng, 0.1)
	_ = c.Execute(TriggerCues{IDs: ids[2:], Release: true})
	if !c.play.stopping[ids[2]] {
		t.Fatal("hold: il rilascio ferma")
	}
	render(eng, 0.2)
	eventually(t, "fermo", func() bool { return !c.Snapshot().Active[ids[2]] })
	// ...but not a voice started by something else in the meantime.
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	_ = c.Execute(StartCue{ID: ids[2]}) // restart from OSC (or GO)
	_ = c.Execute(TriggerCues{IDs: ids[2:], Release: true})
	if c.play.stopping[ids[2]] || !c.Snapshot().Active[ids[2]] {
		t.Fatal("hold: il rilascio non ferma una voce riavviata da altro")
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
		t.Fatal("stesso trigger: partono insieme senza fermarsi")
	}
	_ = c.Execute(TriggerCues{IDs: ids[2:]})
	if !c.play.stopping[ids[0]] || !c.play.stopping[ids[1]] {
		t.Fatal("un altro trigger è un altro lancio")
	}
}
