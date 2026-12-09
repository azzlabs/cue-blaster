package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

const (
	masterMinDB = -60.0 // in fondo al fader = −∞
	masterMaxDB = 6.0
)

func sectionTitle(text string) fyne.CanvasObject {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

func placeholder(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	l.Alignment = fyne.TextAlignCenter
	l.Wrapping = fyne.TextWrapWord
	return container.NewCenter(l)
}

func colHeader(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func formatDB(db float64) string {
	if db <= masterMinDB {
		return i18n.T("level.minus_inf")
	}
	return i18n.T("level.db", db)
}

// bigButtonWidget è un pulsante con testo grande (GO).
type bigButtonWidget struct {
	obj    fyne.CanvasObject
	button *widget.Button
	label  *canvas.Text
}

func bigButton(text string, col color.Color, size fyne.Size) *bigButtonWidget {
	b := widget.NewButton("", nil)
	b.Importance = widget.HighImportance
	label := canvas.NewText(text, col)
	label.TextSize = 28
	label.TextStyle = fyne.TextStyle{Bold: true}
	label.Alignment = fyne.TextAlignCenter
	obj := container.New(layout.NewGridWrapLayout(size), container.NewStack(b, container.NewCenter(label)))
	return &bigButtonWidget{obj: obj, button: b, label: label}
}

// fixedWidth avvolge un oggetto dandogli una larghezza fissa.
func fixedWidth(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, o.MinSize().Height)), o)
}
