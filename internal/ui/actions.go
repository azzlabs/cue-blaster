package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Azioni del menu Modifica e della riproduzione su selezione. Le scorciatoie
// standard (Cmd/Ctrl+Z, X, C, V, A) arrivano qui dal menu anche quando si
// sta scrivendo in un campo: in quel caso vanno al campo.

// focusedEntry restituisce il campo di testo con il focus, se c'è.
func (m *MainWindow) focusedEntry() fyne.Shortcutable {
	switch f := m.win.Canvas().Focused().(type) {
	case *fieldEntry, *widget.Entry:
		return f.(fyne.Shortcutable)
	}
	return nil
}

func (m *MainWindow) clipboardHandle() fyne.Clipboard { return m.app.Clipboard() }

func (m *MainWindow) undo() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutUndo{})
		return
	}
	m.exec(core.Undo{})
}

func (m *MainWindow) redo() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutRedo{})
		return
	}
	m.exec(core.Redo{})
}

func (m *MainWindow) copySelected() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: m.clipboardHandle()})
		return
	}
	ids := m.selectedIDs()
	if len(ids) == 0 {
		return
	}
	m.clipboard = m.clipboard[:0]
	for _, id := range ids {
		if q, _, _ := m.snap.Show.FindCue(id); q != nil {
			m.clipboard = append(m.clipboard, *q.Clone())
		}
	}
	m.showInfo(i18n.T("info.copied", len(m.clipboard)))
	m.refreshMenu()
}

func (m *MainWindow) cutSelected() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutCut{Clipboard: m.clipboardHandle()})
		return
	}
	if len(m.selectedIDs()) == 0 {
		return
	}
	m.copySelected()
	m.removeSelected()
}

func (m *MainWindow) paste() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutPaste{Clipboard: m.clipboardHandle()})
		return
	}
	if len(m.clipboard) == 0 || m.colID == "" {
		return
	}
	after := ""
	if ids := m.selectedIDs(); len(ids) > 0 {
		after = ids[len(ids)-1]
	}
	cues := make([]show.Cue, len(m.clipboard))
	for i := range m.clipboard {
		q := m.clipboard[i].Clone()
		q.ID = show.NewID() // il nucleo li tiene se liberi: così sappiamo cosa selezionare
		cues[i] = *q
	}
	if m.exec(core.PasteCues{CollectionID: m.colID, AfterCueID: after, Cues: cues}) {
		m.snap = m.core.Snapshot()
		clear(m.sel)
		for _, q := range cues {
			m.sel[q.ID] = true
		}
		m.selCueID = cues[0].ID
		m.selectionChanged()
	}
}

func (m *MainWindow) selectAll() {
	if e := m.focusedEntry(); e != nil {
		e.TypedShortcut(&fyne.ShortcutSelectAll{})
		return
	}
	col := m.collection()
	if col == nil || len(col.Cues) == 0 {
		return
	}
	for _, q := range col.Cues {
		m.sel[q.ID] = true
	}
	if m.selCueID == "" {
		m.selCueID = col.Cues[0].ID
	}
	m.selectionChanged()
}

// ---------------------------------------------------------------- riproduzione

func (m *MainWindow) pauseSelected() {
	if m.selCueID != "" {
		m.exec(core.PauseCue{ID: m.selCueID})
	}
}

// setPointHere: I/O sulla cue selezionata in ascolto.
func (m *MainWindow) setPointHere(end bool) {
	if m.selCueID != "" {
		m.exec(core.SetCuePointHere{ID: m.selCueID, End: end})
	}
}

// resetPoint: Alt+I/Alt+O riportano inizio e fine agli estremi del file.
func (m *MainWindow) resetPoint(end bool) {
	ids := m.selectedIDs()
	if len(ids) == 0 {
		return
	}
	zero := 0.0
	f := core.CueFields{Start: &zero}
	if end {
		f = core.CueFields{End: &zero}
	}
	m.exec(core.UpdateCues{IDs: ids, Fields: f})
}

func (m *MainWindow) audition(end bool) {
	if m.selCueID != "" {
		m.exec(core.AuditionCue{ID: m.selCueID, End: end})
	}
}

// renameDialog chiede un nuovo nome in un popup (Invio conferma, Esc annulla).
func (m *MainWindow) renameDialog(title, current string, apply func(name string)) {
	entry := widget.NewEntry()
	entry.SetText(current)
	var d dialog.Dialog
	submit := func() {
		if name := strings.TrimSpace(entry.Text); name != "" && name != current {
			apply(name)
		}
	}
	entry.OnSubmitted = func(string) {
		d.Hide()
		submit()
	}
	d = dialog.NewForm(title, i18n.T("dialog.ok"), i18n.T("dialog.cancel"),
		[]*widget.FormItem{widget.NewFormItem(i18n.T("dialog.name"), entry)},
		func(ok bool) {
			if ok {
				submit()
			}
		}, m.win)
	d.Resize(fyne.NewSize(400, 160))
	d.Show()
	m.win.Canvas().Focus(entry)
	entry.TypedShortcut(&fyne.ShortcutSelectAll{}) // pronto da sostituire
}

// renameCue rinomina una cue con un popup.
func (m *MainWindow) renameCue(id string) {
	q, _, _ := m.snap.Show.FindCue(id)
	if q == nil || m.snap.SceneMode {
		return
	}
	m.renameDialog(i18n.T("dialog.rename_cue"), q.Name, func(name string) {
		m.exec(core.UpdateCues{IDs: []string{id}, Fields: core.CueFields{Name: &name}})
	})
}
