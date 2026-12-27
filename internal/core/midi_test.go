package core

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// fakeMIDI records the messages sent.
type fakeMIDI struct {
	mu   sync.Mutex
	sent [][]byte
}

func (f *fakeMIDI) Send(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, bytes.Clone(b))
	return nil
}

func (f *fakeMIDI) log() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := ""
	for _, b := range f.sent {
		s += fmt.Sprintf("% x;", b)
	}
	return s
}

func addMIDI(t *testing.T, c *Core) string {
	t.Helper()
	if err := c.Execute(AddMIDICue{CollectionID: firstCollection(c).ID}); err != nil {
		t.Fatal(err)
	}
	cues := firstCollection(c).Cues
	return cues[len(cues)-1].ID
}

func TestMIDICueBasics(t *testing.T) {
	c, eng := newTestCore(t)
	out := &fakeMIDI{}
	c.SetMIDIOut(out)
	id := addMIDI(t, c)
	q := cue(c, id)
	if q.Kind() != show.KindMIDI || q.Name != "MIDI" || q.StopOnOtherStart || *q.MIDIOut != show.DefaultMIDIOut() {
		t.Fatalf("cue: %+v %+v", q, q.MIDIOut)
	}
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })

	// Instantaneous: sends the Note On and ends immediately.
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	if out.log() != "90 3c 7f;" {
		t.Fatalf("Note On: %s", out.log())
	}
	render(eng, 0.1)
	eventually(t, "finita", func() bool { return !c.Snapshot().Active[id] })
	if out.log() != "90 3c 7f;" {
		t.Fatalf("senza Note Off: %s", out.log())
	}

	// Edits, undoable.
	cc, ch, num, val := show.MIDIOutCC, 2, 7, 100
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{MIDIType: &cc, MIDIChannel: &ch, MIDINumber: &num, MIDIValue: &val}})
	if b := cue(c, id).MIDIOut.Bytes(); !bytes.Equal(b, []byte{0xB1, 7, 100}) {
		t.Fatalf("CC: % x", b)
	}
	_ = c.Execute(Undo{})
	if *cue(c, id).MIDIOut != show.DefaultMIDIOut() {
		t.Fatalf("annulla: %+v", cue(c, id).MIDIOut)
	}
	tone := filepath.Join(td, "tone-48k-stereo.wav")
	if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{AudioFile: &tone}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("audio su una cue MIDI: %v", err)
	}
	tones := addTones(t, c, 1)
	audio := tones[len(tones)-1]
	if err := c.Execute(UpdateCues{IDs: []string{audio}, Fields: CueFields{MIDINumber: &num}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("MIDI su una cue audio: %v", err)
	}
	for _, f := range []CueFields{{MIDIChannel: ptr(17)}, {MIDINumber: ptr(128)}, {MIDINoteOffAfter: ptr(0.0)}, {MIDIType: ptr("sysex")}} {
		if err := c.Execute(UpdateCues{IDs: []string{id}, Fields: f}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: %v", f, err)
		}
	}
	// Test: sends without starting.
	if err := c.Execute(TestMIDICue{ID: id}); err != nil || c.Snapshot().Active[id] {
		t.Fatalf("prova: %v", err)
	}
	// Not in phones.
	if err := c.Execute(TogglePreviewCue{ID: id}); err == nil {
		t.Fatal("una cue MIDI non va in cuffia")
	}
}

// The Note Off goes out after the time, earlier if the cue is stopped, and before
// the new Note On if the cue is restarted.
func TestMIDINoteOff(t *testing.T) {
	c, eng := newTestCore(t)
	out := &fakeMIDI{}
	c.SetMIDIOut(out)
	id := addMIDI(t, c)
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{MIDINoteOffAfter: ptr(0.5)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })

	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.3)
	if !c.Snapshot().Active[id] || out.log() != "90 3c 7f;" {
		t.Fatalf("attiva fino al Note Off: %s", out.log())
	}
	render(eng, 0.3)
	eventually(t, "Note Off alla fine", func() bool { return out.log() == "90 3c 7f;80 3c 00;" })

	// Early stop (stop all too): Note Off immediately.
	out.sent = nil
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.1)
	_ = c.Execute(StopAll{})
	render(eng, 0.05)
	eventually(t, "Note Off allo stop", func() bool { return out.log() == "90 3c 7f;80 3c 00;" })
	_ = c.Execute(CutAll{}) // the voice was still in the panic fade
	render(eng, 0.05)
	eventually(t, "ferma", func() bool { return !c.Snapshot().Active[id] })

	// Restart with the note pending: Note Off first.
	out.sent = nil
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.1)
	_ = c.Execute(StartCue{ID: id})
	if out.log() != "90 3c 7f;80 3c 00;90 3c 7f;" {
		t.Fatalf("riavvio: %s", out.log())
	}
	render(eng, 0.2)
	if out.log() != "90 3c 7f;80 3c 00;90 3c 7f;" {
		t.Fatalf("la voce vecchia non manda un altro Note Off: %s", out.log())
	}
	// Stop audio does not stop it.
	_ = c.Execute(StopAudio{})
	render(eng, 0.05)
	if !c.Snapshot().Active[id] {
		t.Fatal("stop audio non tocca le cue MIDI")
	}
	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "chiusa", func() bool { return out.log() == "90 3c 7f;80 3c 00;90 3c 7f;80 3c 00;" })
}

// Chaining: "after" starts immediately; with "with" and a delay longer than the
// Note Off, the Note Off goes out at its time and the next one after the delay.
func TestMIDIFollow(t *testing.T) {
	c, eng := newTestCore(t)
	out := &fakeMIDI{}
	c.SetMIDIOut(out)
	id := addMIDI(t, c)
	tones := addTones(t, c, 1)
	next := tones[len(tones)-1]
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Follow: ptr(show.FollowAfter)}})
	eventually(t, "pronte", func() bool {
		s := c.Snapshot()
		return s.Status[id] == StatusReady && s.Status[next] == StatusReady
	})
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.1)
	eventually(t, "after", func() bool { return c.Snapshot().Active[next] })
	_ = c.Execute(CutAll{})
	render(eng, 0.05)
	eventually(t, "fermo", func() bool { return len(c.Snapshot().Active) == 0 })

	out.sent = nil
	_ = c.Execute(UpdateCues{IDs: []string{id}, Fields: CueFields{Follow: ptr(show.FollowWith), FollowDelay: ptr(0.6),
		MIDINoteOffAfter: ptr(0.2)}})
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	_ = c.Execute(ToggleCue{ID: id})
	render(eng, 0.3)
	eventually(t, "Note Off al suo tempo", func() bool { return out.log() == "90 3c 7f;80 3c 00;" })
	if c.Snapshot().Active[next] {
		t.Fatal("la successiva aspetta il ritardo")
	}
	render(eng, 0.4)
	eventually(t, "with dopo il ritardo", func() bool { return c.Snapshot().Active[next] })
	_ = c.Execute(CutAll{})
}

// Without an output the cue starts anyway (the chain continues) with a warning.
func TestMIDINoOutput(t *testing.T) {
	c, eng := newTestCore(t)
	id := addMIDI(t, c)
	eventually(t, "pronta", func() bool { return c.Snapshot().Status[id] == StatusReady })
	events := c.Subscribe()
	if err := c.Execute(ToggleCue{ID: id}); err != nil {
		t.Fatal(err)
	}
	if ev := waitEvent(t, events, EvWarning); ev.Message == "" {
		t.Fatal("avviso")
	}
	render(eng, 0.1)
	eventually(t, "finita", func() bool { return !c.Snapshot().Active[id] })
	if err := c.Execute(TestMIDICue{ID: id}); err == nil {
		t.Fatal("prova senza uscita: errore")
	}
}
