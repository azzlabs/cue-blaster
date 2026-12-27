package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Tooltip: un'etichetta che compare passando sopra un pulsante. Fyne non ne
// ha, e un PopUp non va bene: ogni overlay intercetta mouse e tastiera, così
// il pulsante perderebbe subito il passaggio del mouse. Il tooltip sta invece
// in uno strato sopra il contenuto della finestra che non risponde al mouse
// (contiene solo oggetti non interattivi, che Fyne salta nella ricerca
// dell'oggetto sotto il puntatore).

const tooltipDelay = 500 * time.Millisecond

// tipSide è dove compare il tooltip rispetto al pulsante.
type tipSide int

const (
	tipRight tipSide = iota // a destra (striscia a sinistra della finestra)
	tipLeft                 // a sinistra (striscia a destra)
	tipAbove                // sopra (barra in basso)
)

// tooltips è lo strato dei tooltip di una finestra.
type tooltips struct {
	layer *fyne.Container // senza layout, grande quanto la finestra
	box   *fyne.Container
	bg    *canvas.Rectangle
	text  *canvas.Text
	owner fyne.CanvasObject
	timer *time.Timer
	seq   int
}

func newTooltips() *tooltips {
	t := &tooltips{bg: canvas.NewRectangle(nil), text: canvas.NewText("", nil)}
	t.box = container.NewWithoutLayout(t.bg, t.text)
	t.box.Hide()
	t.layer = container.NewWithoutLayout(t.box)
	return t
}

// wrap mette lo strato dei tooltip sopra content.
func (t *tooltips) wrap(content fyne.CanvasObject) fyne.CanvasObject {
	return container.NewStack(content, t.layer)
}

// show mostra il tooltip di owner dopo tooltipDelay (se il mouse è ancora lì).
func (t *tooltips) show(owner fyne.CanvasObject, text string, side tipSide) {
	if text == "" {
		return
	}
	t.hide(nil)
	t.owner = owner
	t.seq++
	seq := t.seq
	t.timer = time.AfterFunc(tooltipDelay, func() {
		fyne.Do(func() {
			if t.seq == seq && t.owner == owner {
				t.place(owner, text, side)
			}
		})
	})
}

// hide nasconde il tooltip (di owner, o qualunque se owner è nil).
func (t *tooltips) hide(owner fyne.CanvasObject) {
	if owner != nil && owner != t.owner {
		return
	}
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.seq++
	t.owner = nil
	if t.box.Visible() {
		t.box.Hide()
	}
}

func (t *tooltips) place(owner fyne.CanvasObject, text string, side tipSide) {
	drv := fyne.CurrentApp().Driver()
	if drv.CanvasForObject(owner) == nil || drv.CanvasForObject(t.layer) == nil {
		return // il pulsante non è più nella finestra
	}
	th := theme.Current()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	pad := th.Size(theme.SizeNameInnerPadding)
	t.text.Text = text
	t.text.TextSize = th.Size(theme.SizeNameCaptionText)
	t.text.Color = th.Color(theme.ColorNameForeground, v)
	t.bg.FillColor = th.Color(theme.ColorNameMenuBackground, v)
	t.bg.StrokeColor = th.Color(theme.ColorNameSeparator, v)
	t.bg.StrokeWidth = 1
	t.bg.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	ts := t.text.MinSize()
	size := fyne.NewSize(ts.Width+2*pad, ts.Height+pad)
	t.bg.Resize(size)
	t.text.Move(fyne.NewPos(pad, pad/2))
	t.text.Resize(ts)
	t.box.Resize(size)

	// Posizione del pulsante nelle coordinate dello strato.
	pos := drv.AbsolutePositionForObject(owner).Subtract(drv.AbsolutePositionForObject(t.layer))
	os, area := owner.Size(), t.layer.Size()
	gap := th.Size(theme.SizeNamePadding) * 2
	var p fyne.Position
	switch side {
	case tipLeft:
		p = fyne.NewPos(pos.X-size.Width-gap, pos.Y+(os.Height-size.Height)/2)
	case tipAbove:
		p = fyne.NewPos(pos.X+(os.Width-size.Width)/2, pos.Y-size.Height-gap)
	default:
		p = fyne.NewPos(pos.X+os.Width+gap, pos.Y+(os.Height-size.Height)/2)
	}
	p.X = min(max(p.X, gap), max(area.Width-size.Width-gap, gap))
	p.Y = min(max(p.Y, gap), max(area.Height-size.Height-gap, gap))
	t.box.Move(p)
	t.box.Show()
	t.box.Refresh()
}

// tipButton è un pulsante piatto con icona e tooltip.
type tipButton struct {
	widget.Button
	tips *tooltips
	tip  string
	side tipSide
}

func newTipButton(tips *tooltips, icon fyne.Resource, tip string, side tipSide, onTap func()) *tipButton {
	b := &tipButton{tips: tips, tip: tip, side: side}
	b.Icon = icon
	b.OnTapped = onTap
	b.Importance = widget.LowImportance
	b.ExtendBaseWidget(b)
	return b
}

func (b *tipButton) MouseIn(e *desktop.MouseEvent) {
	b.Button.MouseIn(e)
	b.tips.show(b, b.tip, b.side)
}

func (b *tipButton) MouseOut() {
	b.Button.MouseOut()
	b.tips.hide(b)
}

func (b *tipButton) Tapped(e *fyne.PointEvent) {
	b.tips.hide(b)
	b.Button.Tapped(e)
}
