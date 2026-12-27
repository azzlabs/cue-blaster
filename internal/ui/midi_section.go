package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// midiSection is the "MIDI" section of the inspector for MIDI cues (see
// specs/10-external-control.md#midi-cues-m11g).
type midiSection struct {
	p        *inspectorPanel
	typ      *widget.Select
	channel  *wheelEntry
	number   *wheelEntry
	note     *widget.Label // note name next to the number
	value    *wheelEntry
	noteOff  *fieldEntry
	test     *widget.Button
	numForm  *widget.Form
	valForm  *widget.Form
	offForm  *fyne.Container
	describe *widget.Label
	root     fyne.CanvasObject
}

func newMIDISection(p *inspectorPanel) *midiSection {
	s := &midiSection{p: p}
	m := p.m
	labels := make([]string, len(show.MIDIOutTypes))
	for i, t := range show.MIDIOutTypes {
		labels[i] = i18n.T("midi_out." + t)
	}
	s.typ = widget.NewSelect(labels, func(l string) {
		if p.syncing {
			return
		}
		if i := slices.Index(labels, l); i >= 0 {
			p.update(p.ids, core.CueFields{MIDIType: &show.MIDIOutTypes[i]})
		}
		m.win.Canvas().Unfocus()
	})
	s.typ.PlaceHolder = i18n.T("inspector.mixed")
	integer := func(lo, hi int, set func(v int) core.CueFields) *wheelEntry {
		e := newWheelEntry(1, float64(lo), float64(hi), func(ids []string, text string) bool {
			v, err := parseSeconds(text)
			if err != nil || v != math.Trunc(v) || v < float64(lo) || v > float64(hi) {
				m.showWarning(i18n.T("midi_out.bad_value", strings.TrimSpace(text), lo, hi))
				return false
			}
			return p.update(ids, set(int(v)))
		})
		e.onEscape = m.escapeFromField
		return e
	}
	s.channel = integer(1, 16, func(v int) core.CueFields { return core.CueFields{MIDIChannel: &v} })
	s.number = integer(0, 127, func(v int) core.CueFields { return core.CueFields{MIDINumber: &v} })
	s.value = integer(0, 127, func(v int) core.CueFields { return core.CueFields{MIDIValue: &v} })
	s.note = widget.NewLabel("")
	s.note.Importance = widget.LowImportance
	s.noteOff = newFieldEntry(false, func(ids []string, text string) bool {
		if strings.TrimSpace(text) == "" {
			return p.update(ids, core.CueFields{ClearMIDINoteOff: true})
		}
		v, err := parseSeconds(text)
		if err != nil || v <= 0 {
			m.showWarning(i18n.T("warn.bad_number", text))
			return false
		}
		return p.update(ids, core.CueFields{MIDINoteOffAfter: &v})
	})
	s.noteOff.onEscape = m.escapeFromField
	s.test = widget.NewButtonWithIcon(i18n.T("midi_out.test"), theme.MediaPlayIcon(), func() {
		for _, id := range p.ids {
			m.exec(core.TestMIDICue{ID: id})
		}
	})
	s.describe = widget.NewLabel("")
	s.describe.Importance = widget.LowImportance

	s.numForm = widget.NewForm(widget.NewFormItem(i18n.T("midi_out.number"),
		container.NewBorder(nil, nil, nil, fixedWidth(56, s.note), s.number)))
	s.valForm = widget.NewForm(widget.NewFormItem(i18n.T("midi_out.value"), s.value))
	s.offForm = container.NewVBox(
		widget.NewForm(widget.NewFormItem(i18n.T("midi_out.note_off_after"), s.noteOff)),
		hint(i18n.T("midi_out.note_off_hint")))
	s.root = collapsibleSection(m, "midi_out", i18n.T("inspector.midi"),
		widget.NewForm(
			widget.NewFormItem(i18n.T("midi_out.type"), s.typ),
			widget.NewFormItem(i18n.T("midi_out.channel"), s.channel),
		),
		s.numForm, s.valForm, s.offForm,
		container.NewBorder(nil, nil, nil, s.test, s.describe),
	).obj
	return s
}

func (s *midiSection) inputs() []fyne.Disableable { return []fyne.Disableable{s.typ} }

func (s *midiSection) entries() []*fieldEntry {
	return []*fieldEntry{&s.channel.fieldEntry, &s.number.fieldEntry, &s.value.fieldEntry, s.noteOff}
}

// refresh shows the section only if the selection is made of MIDI cues.
func (s *midiSection) refresh(cues []*show.Cue, ids []string) {
	if len(cues) == 0 || slices.ContainsFunc(cues, func(q *show.Cue) bool { return !q.IsMIDI() }) {
		s.root.Hide()
		return
	}
	s.root.Show()
	mixed := i18n.T("inspector.mixed")
	typ, sameType := common(cues, func(q *show.Cue) string { return q.MIDIOut.Type })
	if sameType {
		s.typ.SetSelectedIndex(slices.Index(show.MIDIOutTypes, typ))
	} else {
		s.typ.ClearSelected()
	}
	bindInt := func(e *wheelEntry, get func(m *show.MIDIOut) int) {
		if v, same := common(cues, func(q *show.Cue) int { return get(q.MIDIOut) }); same {
			e.bind(ids, fmt.Sprint(v), "")
		} else {
			e.bind(ids, "", mixed)
		}
	}
	bindInt(s.channel, func(m *show.MIDIOut) int { return m.Channel })
	bindInt(s.number, func(m *show.MIDIOut) int { return m.Number })
	bindInt(s.value, func(m *show.MIDIOut) int { return m.Value })

	// Labels and fields according to the type (with different types: all of them).
	notes := !sameType || typ == show.MIDIOutNoteOn || typ == show.MIDIOutNoteOff
	numLabel, valLabel := "midi_out.number", "midi_out.value"
	switch {
	case sameType && notes:
		numLabel, valLabel = "midi_out.note", "midi_out.velocity"
	case sameType && typ == show.MIDIOutCC:
		numLabel = "midi_out.controller"
	case sameType && typ == show.MIDIOutProgram:
		numLabel = "midi_out.program_number"
	}
	s.numForm.Items[0].Text = i18n.T(numLabel)
	s.valForm.Items[0].Text = i18n.T(valLabel)
	s.numForm.Refresh()
	s.valForm.Refresh()
	if n, same := common(cues, func(q *show.Cue) int { return q.MIDIOut.Number }); same && notes && sameType {
		s.note.SetText(show.NoteName(n))
	} else {
		s.note.SetText("")
	}
	showIf(s.valForm, !sameType || typ != show.MIDIOutProgram)
	if sameType && typ == show.MIDIOutNoteOn {
		s.offForm.Show()
		if d, same := common(cues, func(q *show.Cue) float64 {
			if q.MIDIOut.NoteOffAfter == nil {
				return 0
			}
			return *q.MIDIOut.NoteOffAfter
		}); !same {
			s.noteOff.bind(ids, "", mixed)
		} else if d == 0 {
			s.noteOff.bind(ids, "", i18n.T("midi_out.note_off_never"))
		} else {
			s.noteOff.bind(ids, formatNumber(d, 3), i18n.T("midi_out.note_off_never"))
		}
	} else {
		s.offForm.Hide()
	}
	if len(cues) == 1 {
		s.describe.SetText(cues[0].MIDIOut.Describe())
	} else {
		s.describe.SetText("")
	}
}
