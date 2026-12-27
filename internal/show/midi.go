package show

import (
	"fmt"
	"math"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Cue MIDI (M11g, vedi specs/10-external-control.md#midi-cues-m11g).

// Tipi di messaggio di una cue MIDI (MIDIOut.Type).
const (
	MIDIOutNoteOn  = "note_on"
	MIDIOutNoteOff = "note_off"
	MIDIOutCC      = "cc"
	MIDIOutProgram = "program"
)

// MIDIOutTypes elenca i tipi nell'ordine dell'interfaccia.
var MIDIOutTypes = []string{MIDIOutNoteOn, MIDIOutNoteOff, MIDIOutCC, MIDIOutProgram}

// KindMIDI è il tipo di una cue MIDI.
const KindMIDI = "midi"

// MIDIOut è il messaggio che una cue MIDI manda quando parte.
type MIDIOut struct {
	Type    string `json:"type"`
	Channel int    `json:"channel"` // 1–16
	Number  int    `json:"number"`  // nota, controller o programma (0–127)
	Value   int    `json:"value"`   // velocity o valore del CC (0–127)
	// NoteOffAfter: solo Note On, secondi dopo cui mandare il Note Off (nil
	// = mai).
	NoteOffAfter *float64 `json:"note_off_after"`
}

// DefaultMIDIOut è il messaggio di una cue MIDI nuova.
func DefaultMIDIOut() MIDIOut {
	return MIDIOut{Type: MIDIOutNoteOn, Channel: 1, Number: 60, Value: 127}
}

// IsMIDI dice se la cue è una cue MIDI.
func (q *Cue) IsMIDI() bool { return q.MIDIOut != nil }

// NewMIDICue crea una cue MIDI con il messaggio predefinito. Non si ferma
// quando ne parte un'altra: il Note Off non deve partire prima del tempo.
func (s *Show) NewMIDICue(number, name string, d CueDefaults) *Cue {
	q := s.newCue(number, name, d)
	m := DefaultMIDIOut()
	q.MIDIOut = &m
	q.FadeIn, q.FadeOut, q.Loop, q.FadeOutAtEnd = 0, 0, false, false
	q.StopOthers, q.StopOnOtherStart = false, false
	return q
}

// Normalize riporta il messaggio nei limiti.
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

// Bytes restituisce il messaggio MIDI grezzo.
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

// NoteOff restituisce il Note Off che chiude un Note On (nil per gli altri
// tipi).
func (m MIDIOut) NoteOff() []byte {
	if m.Type != MIDIOutNoteOn {
		return nil
	}
	return []byte{0x80 | byte(min(max(m.Channel, 1), 16)-1), byte(m.Number & 0x7F), 0}
}

var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName restituisce il nome della nota (60 = C3).
func NoteName(n int) string { return fmt.Sprintf("%s%d", noteNames[((n%12)+12)%12], n/12-2) }

// Describe descrive il messaggio per l'interfaccia: "Nota 60 (C3) · vel. 127
// · can. 1", "CC 7 = 100 · can. 2", "PC 5 · can. 1".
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
