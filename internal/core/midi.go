package core

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Cue MIDI (vedi specs/10-controllo-esterno.md#cue-midi-m11g): una traccia
// silenziosa come le immagini; il messaggio parte all'avvio e il Note Off,
// se c'è, alla fine della voce, qualunque ne sia il motivo.

// MIDIOut è l'uscita MIDI dell'app (control.MIDIOutput).
type MIDIOut interface {
	Send(b []byte) error
}

// SetMIDIOut imposta l'uscita MIDI delle cue MIDI (nil = nessuna).
func (c *Core) SetMIDIOut(o MIDIOut) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.midi = o
}

// midiInstant è la durata della traccia di una cue MIDI senza Note Off: la
// cue finisce subito (e la concatenazione "after" parte).
const midiInstant = 0.05

// midiTrackLength è la durata della traccia silenziosa di una cue MIDI:
// quanto il Note Off, o un istante; con "with" almeno quanto il ritardo,
// perché il marcatore del ritardo stia dentro la voce (il Note Off parte
// allora con un suo marcatore, vedi midiMarks).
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

// sendMIDILocked manda un messaggio della cue q; senza uscita (o con un
// errore) avvisa e basta: la cue parte lo stesso.
func (c *Core) sendMIDILocked(q *show.Cue, b []byte) {
	var err error
	if c.midi == nil {
		err = fmt.Errorf("uscita MIDI non disponibile")
	} else {
		err = c.midi.Send(b)
	}
	if err != nil {
		c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("%s: %v (%s non inviato)", q.Name, err, q.MIDIOut.Describe())})
	}
}

// midiMarks aggiunge ai marcatori della voce quello del Note Off, quando la
// traccia è più lunga (per il ritardo di "with"); restituisce l'indice del
// marcatore (-1 = il Note Off parte alla fine della voce). Il motore numera
// i marcatori in ordine di tempo: si restituiscono già ordinati.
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

// startMIDILocked manda il messaggio di una cue MIDI appena partita sulla
// voce vid e tiene in sospeso il suo Note Off.
func (p *player) startMIDILocked(q *show.Cue, vid engine.VoiceID, mark int) {
	p.c.sendMIDILocked(q, q.MIDIOut.Bytes())
	if off := q.MIDIOut.NoteOff(); off != nil && q.MIDIOut.NoteOffAfter != nil {
		p.noteOffs[vid] = pendingNoteOff{cue: q.Clone(), msg: off, mark: mark}
	}
}

// pendingNoteOff è il Note Off di una voce MIDI ancora da mandare.
type pendingNoteOff struct {
	cue  *show.Cue // per l'avviso (la cue può essere stata modificata o tolta)
	msg  []byte
	mark int // marcatore della voce che lo fa partire (-1 = alla fine)
}

// noteOffMark dice se il marcatore mark della voce vid è quello del Note Off.
func (p *player) noteOffMark(vid engine.VoiceID, mark int) bool {
	n, ok := p.noteOffs[vid]
	return ok && n.mark >= 0 && n.mark == mark
}

// flushNoteOffLocked manda il Note Off in sospeso della voce vid, se c'è.
func (p *player) flushNoteOffLocked(vid engine.VoiceID) {
	if n, ok := p.noteOffs[vid]; ok {
		delete(p.noteOffs, vid)
		p.c.sendMIDILocked(n.cue, n.msg)
	}
}

// flushAllNoteOffsLocked manda tutti i Note Off in sospeso (es. cambio del
// motore audio: le voci spariscono senza evento di fine).
func (p *player) flushAllNoteOffsLocked() {
	for vid := range p.noteOffs {
		p.flushNoteOffLocked(vid)
	}
}

// addMIDICueLocked aggiunge una cue MIDI dopo AfterCueID.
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

// testMIDILocked manda il messaggio di una cue MIDI senza avviarla (Prova
// nell'inspector), con il suo Note Off dopo il tempo indicato.
func (c *Core) testMIDILocked(id string) error {
	q, _, _ := c.show.FindCue(id)
	if q == nil {
		return ErrNotFound
	}
	if !q.IsMIDI() {
		return fmt.Errorf("%w: non è una cue MIDI", ErrInvalid)
	}
	if c.midi == nil {
		return fmt.Errorf("uscita MIDI non disponibile")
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

// ---------------------------------------------------------------- modifiche

func (f CueFields) midiEdited() bool {
	return f.MIDIType != nil || f.MIDIChannel != nil || f.MIDINumber != nil || f.MIDIValue != nil ||
		f.MIDINoteOffAfter != nil || f.ClearMIDINoteOff || f.MIDIOut != nil
}

func validateMIDI(f CueFields) error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	in := func(v *int, lo, hi int) bool { return v == nil || (*v >= lo && *v <= hi) }
	if f.MIDIType != nil && !slices.Contains(show.MIDIOutTypes, *f.MIDIType) {
		return bad("tipo di messaggio MIDI")
	}
	if !in(f.MIDIChannel, 1, 16) {
		return bad("il canale MIDI va da 1 a 16")
	}
	if !in(f.MIDINumber, 0, 127) || !in(f.MIDIValue, 0, 127) {
		return bad("i valori MIDI vanno da 0 a 127")
	}
	if d := f.MIDINoteOffAfter; d != nil && !(*d > 0 && !math.IsInf(*d, 0)) {
		return bad("il Note Off deve partire dopo un tempo positivo")
	}
	return nil
}

// checkMIDI controlla che una modifica sia compatibile con il tipo di cue:
// una cue MIDI non ha audio né visivo, le altre non hanno un messaggio MIDI.
func checkMIDI(q *show.Cue, f CueFields) error {
	if q.IsMIDI() {
		if (f.AudioFile != nil && *f.AudioFile != "") || f.VisualFile != nil || f.SlideshowFolder != nil || f.Visual != nil {
			return fmt.Errorf("%w: una cue MIDI non ha audio né visivo", ErrInvalid)
		}
		return nil
	}
	if f.midiEdited() {
		return fmt.Errorf("%w: %s non è una cue MIDI", ErrInvalid, q.Name)
	}
	return nil
}

// applyMIDI applica a q i campi del messaggio e restituisce l'inverso
// (il messaggio intero).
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
