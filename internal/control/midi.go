// Package control receives commands from MIDI controllers and OSC messages and
// sends them to the core (see specs/10-external-control.md). Receive only.
package control

import (
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// MIDIMessage is a recognized MIDI message.
type MIDIMessage struct {
	Type    string // show.MIDINote, show.MIDICC, show.MIDIProgram
	Channel int    // 1–16
	Number  int    // note, controller or program
	Value   int    // velocity (0 = release) or controller value
	Off     bool   // Note Off (or Note On with velocity 0)
}

// ParseMIDI decodes a raw MIDI message. ok is false for messages
// that are not used (sysex, clock, pitch bend…).
func ParseMIDI(b []byte) (m MIDIMessage, ok bool) {
	if len(b) < 2 {
		return m, false
	}
	status, ch := b[0]&0xF0, int(b[0]&0x0F)+1
	m.Channel, m.Number = ch, int(b[1]&0x7F)
	switch status {
	case 0x80, 0x90:
		if len(b) < 3 {
			return m, false
		}
		m.Type, m.Value = show.MIDINote, int(b[2]&0x7F)
		m.Off = status == 0x80 || m.Value == 0
	case 0xB0:
		if len(b) < 3 {
			return m, false
		}
		m.Type, m.Value = show.MIDICC, int(b[2]&0x7F)
	case 0xC0:
		m.Type = show.MIDIProgram
	default:
		return m, false
	}
	return m, true
}

// Trigger returns the trigger that describes the message (on its channel).
func (m MIDIMessage) Trigger() show.MIDITrigger {
	return show.MIDITrigger{Type: m.Type, Channel: m.Channel, Number: m.Number}
}

// Matches reports whether the message matches the trigger (channel 0 = any).
func (m MIDIMessage) Matches(t show.MIDITrigger) bool {
	return t.Type == m.Type && t.Number == m.Number && (t.Channel == 0 || t.Channel == m.Channel)
}

// NoteName returns the note name (60 = C3).
func NoteName(n int) string { return show.NoteName(n) }

// Describe describes a trigger for the interface: "Note 60 (C3) · ch. 1".
func Describe(t show.MIDITrigger) string {
	ch := i18n.T("msg.midi_channel", t.Channel)
	if t.Channel == 0 {
		ch = i18n.T("msg.midi_all_channels")
	}
	switch t.Type {
	case show.MIDINote:
		return i18n.T("msg.midi_note", t.Number, NoteName(t.Number), ch)
	case show.MIDICC:
		return fmt.Sprintf("CC %d · %s", t.Number, ch)
	case show.MIDIProgram:
		return fmt.Sprintf("PC %d · %s", t.Number, ch)
	}
	return "?"
}

// describeMessage describes a received message (monitor).
func describeMessage(m MIDIMessage) string {
	s := Describe(m.Trigger())
	switch {
	case m.Type == show.MIDINote && m.Off:
		s += " · rilascio"
	case m.Type == show.MIDINote:
		s += fmt.Sprintf(" · vel. %d", m.Value)
	case m.Type == show.MIDICC:
		s += i18n.T("msg.midi_value", m.Value)
	}
	return s
}
