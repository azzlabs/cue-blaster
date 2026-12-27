package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Copy/paste and show presets of compressor and EQ (see
// specs/06-dynamics-and-leveling.md#copy-and-presets).

// showPresetPrefix tells show presets apart from fixed ones in the menu.
const showPresetPrefix = "★ "

// moreButton is the "⋯" button that opens a menu built on the spot.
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

// askPresetName asks for the name of a new show preset.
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

// menuItem creates a menu item, disabled if disabled.
func menuItem(label string, disabled bool, run func()) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, run)
	it.Disabled = disabled
	return it
}
