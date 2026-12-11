package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Copia/incolla e preset dello show di compressore ed EQ (vedi
// specs/06-dinamica-livellamento.md#copia-e-preset).

// showPresetPrefix distingue nel menu i preset dello show da quelli fissi.
const showPresetPrefix = "★ "

// moreButton è il pulsante "⋯" che apre un menu costruito al momento.
func moreButton(m *MainWindow, items func() []*fyne.MenuItem) *widget.Button {
	var b *widget.Button
	b = widget.NewButtonWithIcon("", theme.MoreHorizontalIcon(), func() {
		c := m.win.Canvas()
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(b)
		widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items()...), c, pos.Add(fyne.NewPos(0, b.Size().Height)))
	})
	b.Importance = widget.LowImportance
	return b
}

// askPresetName chiede il nome di un nuovo preset dello show.
func (m *MainWindow) askPresetName(title string, then func(name string)) {
	e := widget.NewEntry()
	e.SetPlaceHolder(i18n.T("preset.name_hint"))
	d := dialog.NewForm(title, i18n.T("preset.save"), i18n.T("dialog.cancel"),
		[]*widget.FormItem{widget.NewFormItem(i18n.T("preset.name"), e)}, func(ok bool) {
			if name := strings.TrimSpace(e.Text); ok && name != "" {
				then(name)
			}
		}, m.win)
	d.Resize(fyne.NewSize(380, d.MinSize().Height))
	d.Show()
	m.win.Canvas().Focus(e)
}

// menuItem crea una voce di menu, disattivata se disabled.
func menuItem(label string, disabled bool, run func()) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, run)
	it.Disabled = disabled
	return it
}
