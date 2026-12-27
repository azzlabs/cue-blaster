package show

import (
	"fmt"
	"math"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// MIDI cues (M11g, see specs/10-external-control.md#midi-cues-m11g).

// Message types of a MIDI cue (MIDIOut.Type).
const (
	MIDIOutNoteOn  = "note_on"
	MIDIOutNoteOff = "note_off"
	MIDIOutCC      = "cc"
	MIDIOutProgram = "program"
)

// MIDIOutTypes lists the types in interface order.
var MIDIOutTypes = []string{MIDIOutNoteOn, MIDIOutNoteOff, MIDIOutCC, MIDIOutProgram}

// KindMIDI is the type of a MIDI cue.
const KindMIDI = "midi"

// MIDIOut is the message a MIDI cue sends when it starts.
type MIDIOut struct {
	Type    string `json:"type"`
	Channel int    `json:"channel"` // 1–16
	Number  int    `json:"number"`  // note, controller or program (0–127)
	Value   int    `json:"value"`   // velocity or CC value (0–127)
	// NoteOffAfter: Note On only, seconds after which to send the Note Off (nil
	// = never).
	NoteOffAfter *float64 `json:"note_off_after"`
}

// DefaultMIDIOut is the message of a new MIDI cue.
func DefaultMIDIOut() MIDIOut {
	return MIDIOut{Type: MIDIOutNoteOn, Channel: 1, Number: 60, Value: 127}
}

// IsMIDI reports whether the cue is a MIDI cue.
func (q *Cue) IsMIDI() bool { return q.MIDIOut != nil }

// NewMIDICue creates a MIDI cue with the default message. It does not stop
// when another one starts: the Note Off must not go out early.
func (s *Show) NewMIDICue(number, name string, d CueDefaults) *Cue {
	q := s.newCue(number, name, d)
	m := DefaultMIDIOut()
	q.MIDIOut = &m
	q.FadeIn, q.FadeOut, q.Loop, q.FadeOutAtEnd = 0, 0, false, false
	q.StopOthers, q.StopOnOtherStart = false, false
	return q
}

// Normalize brings the message back within limits.
func (m *MIDIOut) Normalize() {
	clamp := func(v, lo, hi int) int { return min(max(v, lo), hi) }
	found := false
	for _, t := range MIDIOutTypes {
		found = found || m.Type == t
	}
	if !found {
		m.Type = MIDIOutNoteOn
	}
	m.Channel = clamp(m.Channel, 1, 16)
	m.Number = clamp(m.Number, 0, 127)
	m.Value = clamp(m.Value, 0, 127)
	if d := m.NoteOffAfter; m.Type != MIDIOutNoteOn || (d != nil && (*d <= 0 || math.IsNaN(*d) || math.IsInf(*d, 0))) {
		m.NoteOffAfter = nil
	}
}

// Bytes returns the raw MIDI message.
func (m MIDIOut) Bytes() []byte {
	ch := byte(min(max(m.Channel, 1), 16) - 1)
	n, v := byte(m.Number&0x7F), byte(m.Value&0x7F)
	switch m.Type {
	case MIDIOutNoteOff:
		return []byte{0x80 | ch, n, v}
	case MIDIOutCC:
		return []byte{0xB0 | ch, n, v}
	case MIDIOutProgram:
		return []byte{0xC0 | ch, n}
	}
	return []byte{0x90 | ch, n, v}
}

// NoteOff returns the Note Off that closes a Note On (nil for the other
// types).
func (m MIDIOut) NoteOff() []byte {
	if m.Type != MIDIOutNoteOn {
		return nil
	}
	return []byte{0x80 | byte(min(max(m.Channel, 1), 16)-1), byte(m.Number & 0x7F), 0}
}

var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName returns the note name (60 = C3).
func NoteName(n int) string { return fmt.Sprintf("%s%d", noteNames[((n%12)+12)%12], n/12-2) }

// Describe describes the message for the interface: "Note 60 (C3) · vel. 127
// · ch. 1", "CC 7 = 100 · ch. 2", "PC 5 · ch. 1".
func (m MIDIOut) Describe() string {
	ch := i18n.T("msg.midi_channel", m.Channel)
	switch m.Type {
	case MIDIOutNoteOff:
		return fmt.Sprintf("Note Off %d (%s) · %s", m.Number, NoteName(m.Number), ch)
	case MIDIOutCC:
		return fmt.Sprintf("CC %d = %d · %s", m.Number, m.Value, ch)
	case MIDIOutProgram:
		return fmt.Sprintf("PC %d · %s", m.Number, ch)
	}
	return i18n.T("msg.midi_note_vel", m.Number, NoteName(m.Number), m.Value, ch)
}
