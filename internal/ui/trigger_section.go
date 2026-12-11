package ui

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/control"
	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// triggerSection è la sezione "Controllo esterno" dell'inspector: trigger
// MIDI della cue (solo con una cue) e comportamento (anche con più cue).
type triggerSection struct {
	m        *MainWindow
	ids      []string
	root     fyne.CanvasObject
	single   fyne.CanvasObject
	label    *widget.Label
	learn    *widget.Button
	clear    *widget.Button
	mode     *widget.Select
	learning bool
	syncing  bool
}

func newTriggerSection(m *MainWindow) *triggerSection {
	s := &triggerSection{m: m}
	s.label = widget.NewLabel("")
	s.label.Wrapping = fyne.TextWrapWord
	s.learn = widget.NewButtonWithIcon(i18n.T("ext.learn"), theme.MediaRecordIcon(), s.toggleLearn)
	s.clear = widget.NewButtonWithIcon(i18n.T("ext.clear"), theme.ContentClearIcon(), func() {
		if q, _, _ := m.snap.Show.FindCue(s.ids[0]); len(s.ids) == 1 && q != nil && q.Trigger != nil {
			m.exec(core.UpdateCues{IDs: s.ids, Fields: core.CueFields{ClearTrigger: true}})
		}
	})
	labels := []string{i18n.T("ext.mode.restart"), i18n.T("ext.mode.toggle"), i18n.T("ext.mode.hold")}
	s.mode = widget.NewSelect(labels, func(l string) {
		if s.syncing {
			return
		}
		if i := slices.Index(labels, l); i >= 0 {
			m.exec(core.UpdateCues{IDs: s.ids, Fields: core.CueFields{TriggerMode: &show.TriggerModes[i]}})
		}
		m.win.Canvas().Unfocus()
	})
	s.mode.PlaceHolder = i18n.T("inspector.mixed")
	s.single = container.NewVBox(s.label, container.NewGridWithColumns(2, s.learn, s.clear))
	s.root = collapsibleSection(m, "external", i18n.T("ext.section"),
		s.single,
		widget.NewForm(widget.NewFormItem(i18n.T("ext.mode"), s.mode)),
		hint(i18n.T("ext.section_hint")),
	).obj
	return s
}

func (s *triggerSection) inputs() []fyne.Disableable {
	return []fyne.Disableable{s.learn, s.clear, s.mode}
}

func (s *triggerSection) toggleLearn() {
	if s.learning {
		s.stopLearn()
		return
	}
	if len(s.ids) != 1 {
		return
	}
	s.learning = true
	s.learn.SetText(i18n.T("ext.learning"))
	s.learn.Importance = widget.HighImportance
	s.learn.Refresh()
	s.m.learnTrigger(s.ids[0], s.stopLearn)
}

// stopLearn chiude (o annulla) l'ascolto di Impara.
func (s *triggerSection) stopLearn() {
	if !s.learning {
		return
	}
	s.learning = false
	s.m.ext.router.Learn(nil)
	s.learn.SetText(i18n.T("ext.learn"))
	s.learn.Importance = widget.MediumImportance
	s.learn.Refresh()
}

func (s *triggerSection) refresh(cues []*show.Cue, ids []string) {
	if !slices.Equal(ids, s.ids) {
		s.stopLearn() // selezione cambiata
	}
	s.ids = ids
	s.syncing = true
	defer func() { s.syncing = false }()
	if mode, same := common(cues, func(q *show.Cue) string { return q.Mode() }); same {
		s.mode.SetSelectedIndex(slices.Index(show.TriggerModes, mode))
	} else {
		s.mode.ClearSelected()
	}
	if len(cues) != 1 {
		s.single.Hide()
		return
	}
	s.single.Show()
	if t := cues[0].MIDITrigger(); t != nil {
		s.label.SetText(control.Describe(*t))
		s.clear.Enable()
	} else {
		s.label.SetText(i18n.T("ext.none"))
		s.clear.Disable()
	}
}
