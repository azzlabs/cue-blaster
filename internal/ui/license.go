package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	cueblaster "github.com/azzlabs/cue-blaster"
	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// License window (Help → License): the GPL text and the third-party notices,
// embedded in the binary. The texts are in English, as published.

// licenseText shows a long text in a monospaced, selectable label inside a
// scroll container. A label draws one text object per line; a TextGrid would
// draw one per character (the notices are thousands of lines), and the
// TextGrid's own scrolling does not render reliably.
func licenseText(text string) *container.Scroll {
	l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	l.Selectable = true
	return container.NewScroll(l)
}

// openLicense opens (or brings to the front) the License window.
func (m *MainWindow) openLicense() {
	if m.licenseWin != nil {
		m.licenseWin.Show()
		m.licenseWin.RequestFocus()
		return
	}
	w := m.app.NewWindow(i18n.T("license.title"))
	m.licenseWin = w
	intro := widget.NewLabel(i18n.T("license.intro"))
	intro.Wrapping = fyne.TextWrapWord
	tabs := container.NewAppTabs(
		container.NewTabItem(i18n.T("license.gpl"), licenseText(cueblaster.License)),
		container.NewTabItem(i18n.T("license.third_party"), licenseText(cueblaster.ThirdPartyNotices)),
	)
	w.SetContent(container.NewBorder(intro, nil, nil, nil, tabs))
	w.Resize(fyne.NewSize(820, 680))
	w.SetCloseIntercept(func() {
		m.licenseWin = nil
		w.Close()
	})
	w.Show()
}
