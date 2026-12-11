// Package control riceve comandi da controller MIDI e da messaggi OSC e li
// manda al nucleo (vedi specs/10-controllo-esterno.md). Solo ricezione.
package control

import (
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// MIDIMessage è un messaggio MIDI riconosciuto.
type MIDIMessage struct {
	Type    string // show.MIDINote, show.MIDICC, show.MIDIProgram
	Channel int    // 1–16
	Number  int    // nota, controller o programma
	Value   int    // velocity (0 = rilascio) o valore del controller
	Off     bool   // Note Off (o Note On con velocity 0)
}

// ParseMIDI decodifica un messaggio MIDI grezzo. ok è false per i messaggi
// che non si usano (sysex, clock, pitch bend…).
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

// Trigger restituisce il trigger che descrive il messaggio (sul suo canale).
func (m MIDIMessage) Trigger() show.MIDITrigger {
	return show.MIDITrigger{Type: m.Type, Channel: m.Channel, Number: m.Number}
}

// Matches dice se il messaggio corrisponde al trigger (canale 0 = qualsiasi).
func (m MIDIMessage) Matches(t show.MIDITrigger) bool {
	return t.Type == m.Type && t.Number == m.Number && (t.Channel == 0 || t.Channel == m.Channel)
}

var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName restituisce il nome della nota (60 = C3).
func NoteName(n int) string { return fmt.Sprintf("%s%d", noteNames[n%12], n/12-2) }

// Describe descrive un trigger per l'interfaccia: "Nota 60 (C3) · can. 1".
func Describe(t show.MIDITrigger) string {
	ch := fmt.Sprintf("can. %d", t.Channel)
	if t.Channel == 0 {
		ch = "tutti i canali"
	}
	switch t.Type {
	case show.MIDINote:
		return fmt.Sprintf("Nota %d (%s) · %s", t.Number, NoteName(t.Number), ch)
	case show.MIDICC:
		return fmt.Sprintf("CC %d · %s", t.Number, ch)
	case show.MIDIProgram:
		return fmt.Sprintf("PC %d · %s", t.Number, ch)
	}
	return "?"
}

// describeMessage descrive un messaggio ricevuto (monitor).
func describeMessage(m MIDIMessage) string {
	s := Describe(m.Trigger())
	switch {
	case m.Type == show.MIDINote && m.Off:
		s += " · rilascio"
	case m.Type == show.MIDINote:
		s += fmt.Sprintf(" · vel. %d", m.Value)
	case m.Type == show.MIDICC:
		s += fmt.Sprintf(" · valore %d", m.Value)
	}
	return s
}
