package core

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// MIDI cues (see specs/10-external-control.md#midi-cues-m11g): a silent
// track like images; the message goes out on start and the Note Off,
// if any, at the end of the voice, whatever the reason.

// MIDIOut is the app's MIDI output (control.MIDIOutput).
type MIDIOut interface {
	Send(b []byte) error
}

// SetMIDIOut sets the MIDI output for MIDI cues (nil = none).
func (c *Core) SetMIDIOut(o MIDIOut) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.midi = o
}

// midiInstant is the track duration of a MIDI cue without Note Off: the
// cue ends immediately (and "after" chaining starts).
const midiInstant = 0.05

// midiTrackLength is the duration of a MIDI cue's silent track:
// as long as the Note Off, or an instant; with "with" at least as long as the delay,
// so that the delay mark lies within the voice (the Note Off then goes out
// with a mark of its own, see midiMarks).
func midiTrackLength(q *show.Cue) float64 {
	d := midiInstant
	if m := q.MIDIOut; m.Type == show.MIDIOutNoteOn && m.NoteOffAfter != nil {
		d = max(*m.NoteOffAfter, midiInstant)
	}
	if q.Follow == show.FollowWith && q.FollowDelay > 0 {
		d = max(d, q.FollowDelay+midiInstant)
	}
	return d
}

// sendMIDILocked sends a message of cue q; without an output (or with an
// error) it just warns: the cue starts anyway.
func (c *Core) sendMIDILocked(q *show.Cue, b []byte) {
	var err error
	if c.midi == nil {
		err = i18n.Errorf("err.no_midi_output")
	} else {
		err = c.midi.Send(b)
	}
	if err != nil {
		c.emit(Event{Kind: EvWarning, Message: i18n.T("msg.midi_not_sent", q.Name, err, q.MIDIOut.Describe())})
	}
}

// midiMarks adds the Note Off mark to the voice marks, when the
// track is longer (for the "with" delay); it returns the index of the
// mark (-1 = the Note Off goes out at the end of the voice). The engine numbers
// marks in time order: they are returned already sorted.
func midiMarks(q *show.Cue, marks []float64) ([]float64, int) {
	m := q.MIDIOut
	if m.Type != show.MIDIOutNoteOn || m.NoteOffAfter == nil || *m.NoteOffAfter >= midiTrackLength(q)-1e-9 {
		return marks, -1
	}
	off := *m.NoteOffAfter
	out := append(slices.Clone(marks), off)
	slices.SortStableFunc(out, func(a, b float64) int { return cmp.Compare(a, b) })
	i := len(out) - 1
	for i > 0 && out[i] != off {
		i--
	}
	return out, i
}

// startMIDILocked sends the message of a MIDI cue that just started on
// voice vid and keeps its Note Off pending.
func (p *player) startMIDILocked(q *show.Cue, vid engine.VoiceID, mark int) {
	p.c.sendMIDILocked(q, q.MIDIOut.Bytes())
	if off := q.MIDIOut.NoteOff(); off != nil && q.MIDIOut.NoteOffAfter != nil {
		p.noteOffs[vid] = pendingNoteOff{cue: q.Clone(), msg: off, mark: mark}
	}
}

// pendingNoteOff is the Note Off of a MIDI voice still to be sent.
type pendingNoteOff struct {
	cue  *show.Cue // for the warning (the cue may have been edited or removed)
	msg  []byte
	mark int // mark of the voice that triggers it (-1 = at the end)
}

// noteOffMark reports whether mark mark of voice vid is the Note Off one.
func (p *player) noteOffMark(vid engine.VoiceID, mark int) bool {
	n, ok := p.noteOffs[vid]
	return ok && n.mark >= 0 && n.mark == mark
}

// flushNoteOffLocked sends the pending Note Off of voice vid, if any.
func (p *player) flushNoteOffLocked(vid engine.VoiceID) {
	if n, ok := p.noteOffs[vid]; ok {
		delete(p.noteOffs, vid)
		p.c.sendMIDILocked(n.cue, n.msg)
	}
}

// flushAllNoteOffsLocked sends all pending Note Offs (e.g. audio engine
// change: voices disappear without an end event).
func (p *player) flushAllNoteOffsLocked() {
	for vid := range p.noteOffs {
		p.flushNoteOffLocked(vid)
	}
}

// addMIDICueLocked adds a MIDI cue after AfterCueID.
func (c *Core) addMIDICueLocked(x AddMIDICue) error {
	col, _ := c.show.Collection(x.CollectionID)
	if col == nil {
		if len(c.show.Collections) == 0 {
			return ErrNoCollection
		}
		col = c.show.Collections[0]
	}
	at := len(col.Cues)
	if x.AfterCueID != "" {
		if i := col.IndexOf(x.AfterCueID); i >= 0 {
			at = i + 1
		}
	}
	q := c.show.NewMIDICue(col.NextNumber(), "MIDI", c.defaults.Cue)
	return c.doLocked(opInsertCues{colID: col.ID, index: at, cues: []*show.Cue{q}}, "")
}

// testMIDILocked sends the message of a MIDI cue without starting it (Test
// in the inspector), with its Note Off after the given time.
func (c *Core) testMIDILocked(id string) error {
	q, _, _ := c.show.FindCue(id)
	if q == nil {
		return ErrNotFound
	}
	if !q.IsMIDI() {
		return i18n.Errorf("err.not_midi_cue", ErrInvalid)
	}
	if c.midi == nil {
		return i18n.Errorf("err.no_midi_output")
	}
	if err := c.midi.Send(q.MIDIOut.Bytes()); err != nil {
		return err
	}
	if off := q.MIDIOut.NoteOff(); off != nil && q.MIDIOut.NoteOffAfter != nil {
		out := c.midi
		time.AfterFunc(time.Duration(*q.MIDIOut.NoteOffAfter*float64(time.Second)), func() { _ = out.Send(off) })
	}
	return nil
}

// ---------------------------------------------------------------- edits

func (f CueFields) midiEdited() bool {
	return f.MIDIType != nil || f.MIDIChannel != nil || f.MIDINumber != nil || f.MIDIValue != nil ||
		f.MIDINoteOffAfter != nil || f.ClearMIDINoteOff || f.MIDIOut != nil
}

func validateMIDI(f CueFields) error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	in := func(v *int, lo, hi int) bool { return v == nil || (*v >= lo && *v <= hi) }
	if f.MIDIType != nil && !slices.Contains(show.MIDIOutTypes, *f.MIDIType) {
		return bad(i18n.T("err.midi_type"))
	}
	if !in(f.MIDIChannel, 1, 16) {
		return bad(i18n.T("err.midi_channel"))
	}
	if !in(f.MIDINumber, 0, 127) || !in(f.MIDIValue, 0, 127) {
		return bad(i18n.T("err.midi_values"))
	}
	if d := f.MIDINoteOffAfter; d != nil && !(*d > 0 && !math.IsInf(*d, 0)) {
		return bad(i18n.T("err.midi_note_off"))
	}
	return nil
}

// checkMIDI checks that an edit is compatible with the cue type:
// a MIDI cue has no audio or visual, the others have no MIDI message.
func checkMIDI(q *show.Cue, f CueFields) error {
	if q.IsMIDI() {
		if (f.AudioFile != nil && *f.AudioFile != "") || f.VisualFile != nil || f.SlideshowFolder != nil || f.Visual != nil {
			return i18n.Errorf("err.midi_no_audio", ErrInvalid)
		}
		return nil
	}
	if f.midiEdited() {
		return i18n.Errorf("err.cue_not_midi", ErrInvalid, q.Name)
	}
	return nil
}

// applyMIDI applies the message fields to q and returns the inverse
// (the whole message).
func applyMIDI(q *show.Cue, f CueFields, inv *CueFields) {
	if !f.midiEdited() || q.MIDIOut == nil {
		return
	}
	old := *q.MIDIOut
	inv.MIDIOut = &old
	m := *q.MIDIOut
	if f.MIDIOut != nil {
		m = *f.MIDIOut
	}
	if f.MIDIType != nil {
		m.Type = *f.MIDIType
	}
	if f.MIDIChannel != nil {
		m.Channel = *f.MIDIChannel
	}
	if f.MIDINumber != nil {
		m.Number = *f.MIDINumber
	}
	if f.MIDIValue != nil {
		m.Value = *f.MIDIValue
	}
	switch {
	case f.ClearMIDINoteOff:
		m.NoteOffAfter = nil
	case f.MIDINoteOffAfter != nil:
		d := *f.MIDINoteOffAfter
		m.NoteOffAfter = &d
	}
	m.Normalize()
	q.MIDIOut = &m
}
