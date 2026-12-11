package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// scrubBar è la barra di avanzamento di una cue in riproduzione: mostra
// posizione e tempo restante e, se la durata è finita, permette di spostarsi
// col click o trascinando. Al passaggio del mouse indica il minutaggio sotto
// il puntatore.
type scrubBar struct {
	widget.BaseWidget

	pos, length float64
	hover       float32 // x del puntatore; < 0 = fuori
	dragging    bool
	dragT       float64
	alert       bool

	onSeek func(t float64)
}

func newScrubBar(onSeek func(t float64)) *scrubBar {
	b := &scrubBar{hover: -1, onSeek: onSeek}
	b.ExtendBaseWidget(b)
	return b
}

func (b *scrubBar) set(pos, length float64) {
	if pos == b.pos && length == b.length {
		return
	}
	b.pos, b.length = pos, length
	b.Refresh()
}

// setAlert colora di rosso il tempo (lampeggio degli ultimi secondi).
func (b *scrubBar) setAlert(on bool) {
	if on != b.alert {
		b.alert = on
		b.Refresh()
	}
}

func (b *scrubBar) seekable() bool { return b.length > 0 && b.onSeek != nil }

func (b *scrubBar) tOf(x float32) float64 {
	w := b.Size().Width
	if w <= 0 {
		return 0
	}
	return min(max(float64(x/w), 0), 1) * b.length
}

func (b *scrubBar) Tapped(e *fyne.PointEvent) {
	if b.seekable() {
		t := b.tOf(e.Position.X)
		b.pos = t
		b.onSeek(t)
		b.Refresh()
	}
}

func (b *scrubBar) Dragged(e *fyne.DragEvent) {
	if !b.seekable() {
		return
	}
	b.dragging = true
	b.hover = min(max(e.Position.X, 0), b.Size().Width)
	b.dragT = b.tOf(b.hover)
	b.Refresh()
}

func (b *scrubBar) DragEnd() {
	if !b.dragging {
		return
	}
	b.dragging = false
	b.pos = b.dragT
	b.onSeek(b.dragT)
	b.Refresh()
}

func (b *scrubBar) MouseIn(e *desktop.MouseEvent) { b.MouseMoved(e) }

func (b *scrubBar) MouseMoved(e *desktop.MouseEvent) {
	if !b.seekable() {
		return
	}
	b.hover = e.Position.X
	b.Refresh()
}

func (b *scrubBar) MouseOut() {
	if b.dragging {
		return
	}
	b.hover = -1
	b.Refresh()
}

// Cursor: la manina dove si può cliccare.
func (b *scrubBar) Cursor() desktop.Cursor {
	if b.seekable() {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

func (b *scrubBar) MinSize() fyne.Size {
	return fyne.NewSize(60, theme.TextSize()+2*theme.InnerPadding())
}

func (b *scrubBar) CreateRenderer() fyne.WidgetRenderer {
	r := &scrubRenderer{b: b}
	r.bg = canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	r.bg.CornerRadius = theme.InputRadiusSize()
	r.fill = canvas.NewRectangle(theme.Color(theme.ColorNamePrimary))
	r.fill.CornerRadius = theme.InputRadiusSize()
	r.text = canvas.NewText("", theme.Color(theme.ColorNameForeground))
	r.text.Alignment = fyne.TextAlignCenter
	r.cursor = canvas.NewRectangle(theme.Color(theme.ColorNameForeground))
	r.tipBg = canvas.NewRectangle(theme.Color(theme.ColorNameOverlayBackground))
	r.tipBg.CornerRadius = 3
	r.tip = canvas.NewText("", theme.Color(theme.ColorNameForeground))
	r.tip.TextStyle = fyne.TextStyle{Bold: true}
	return r
}

type scrubRenderer struct {
	b                *scrubBar
	bg, fill, cursor *canvas.Rectangle
	tipBg            *canvas.Rectangle
	text, tip        *canvas.Text
}

func (r *scrubRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.fill, r.text, r.cursor, r.tipBg, r.tip}
}
func (r *scrubRenderer) MinSize() fyne.Size { return r.b.MinSize() }
func (r *scrubRenderer) Destroy()           {}

func (r *scrubRenderer) Layout(size fyne.Size) {
	b := r.b
	r.bg.Resize(size)
	frac := float32(0)
	if b.length > 0 {
		frac = float32(min(max(b.pos/b.length, 0), 1))
	}
	if b.dragging {
		frac = float32(b.dragT / b.length)
	}
	r.fill.Resize(fyne.NewSize(size.Width*frac, size.Height))
	ts := r.text.MinSize()
	r.text.Move(fyne.NewPos(0, (size.Height-ts.Height)/2))
	r.text.Resize(fyne.NewSize(size.Width, ts.Height))

	if b.hover < 0 || !b.seekable() {
		r.cursor.Hide()
		r.tipBg.Hide()
		r.tip.Hide()
		return
	}
	x := min(max(b.hover, 0), size.Width)
	r.cursor.Show()
	r.cursor.Move(fyne.NewPos(x-1, 0))
	r.cursor.Resize(fyne.NewSize(2, size.Height))
	r.tip.Text = formatTimeTenths(b.tOf(x))
	tip := r.tip.MinSize()
	pad := float32(4)
	tw, th := tip.Width+2*pad, tip.Height+2
	tx := x + 4 // a destra del cursore, a sinistra se non c'è posto
	if tx+tw > size.Width {
		tx = x - 4 - tw
	}
	ty := (size.Height - th) / 2
	r.tipBg.Show()
	r.tipBg.Move(fyne.NewPos(tx, ty))
	r.tipBg.Resize(fyne.NewSize(tw, th))
	r.tip.Show()
	r.tip.Move(fyne.NewPos(tx+pad, ty+1))
	r.tip.Resize(tip)
}

func (r *scrubRenderer) Refresh() {
	b := r.b
	r.bg.FillColor = theme.Color(theme.ColorNameInputBackground)
	fill := theme.Color(theme.ColorNamePrimary)
	if c, ok := fill.(color.NRGBA); ok {
		fill = withAlpha(c, 0xb0)
	}
	r.fill.FillColor = fill
	if b.length <= 0 {
		r.text.Text = formatTime(b.pos) + "  /  ∞"
	} else {
		r.text.Text = formatTime(b.pos) + "  /  −" + formatTime(b.length-b.pos)
	}
	r.text.Color = theme.Color(theme.ColorNameForeground)
	r.text.TextStyle.Bold = b.alert
	if b.alert {
		r.text.Color = ColorError
	}
	r.tip.Color = theme.Color(theme.ColorNameForeground)
	r.tipBg.FillColor = theme.Color(theme.ColorNameBackground)
	r.tipBg.StrokeColor = theme.Color(theme.ColorNameForeground)
	r.tipBg.StrokeWidth = 1
	r.cursor.FillColor = theme.Color(theme.ColorNameForeground)
	r.Layout(b.Size())
	canvas.Refresh(b)
}

// formatTimeTenths: m:ss.d (o h:mm:ss.d).
func formatTimeTenths(sec float64) string {
	s := formatTimeMS(sec)
	return s[:len(s)-2]
}
