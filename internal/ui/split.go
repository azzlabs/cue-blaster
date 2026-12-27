package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// panelSplit è un divisore orizzontale tra due parti, come container.Split
// (stesso aspetto e trascinamento), con in più:
//   - doppio click sul divisore: chiama onToggle (chiude o riapre il pannello);
//   - collassato: una delle due parti (collapsed = -1 la prima, +1 la seconda)
//     resta larga quanto la sua MinSize (la striscia del pannello chiuso) e il
//     divisore non si trascina.
//
// container.Split non permette di intercettare il doppio click sul divisore.
type panelSplit struct {
	widget.BaseWidget
	leading, trailing fyne.CanvasObject
	Offset            float64 // frazione dello spazio alla prima parte (se non collassato)
	collapsed         int
	onToggle          func()
	div               *splitDivider
}

func newPanelSplit(leading, trailing fyne.CanvasObject, offset float64, collapsed int, onToggle func()) *panelSplit {
	s := &panelSplit{leading: leading, trailing: trailing, Offset: offset, collapsed: collapsed, onToggle: onToggle}
	s.div = &splitDivider{split: s}
	s.div.ExtendBaseWidget(s.div)
	s.ExtendBaseWidget(s)
	return s
}

func (s *panelSplit) CreateRenderer() fyne.WidgetRenderer { return &panelSplitRenderer{s: s} }

func (s *panelSplit) thickness() float32 {
	if t := s.Theme().Size(theme.SizeNameSplitThickness); t > 0 {
		return t
	}
	return 6
}

// lengths restituisce la larghezza delle due parti per la larghezza total.
func (s *panelSplit) lengths(total float32) (float32, float32) {
	avail := max(total-s.thickness(), 0)
	lMin, tMin := s.leading.MinSize().Width, s.trailing.MinSize().Width
	var lw float32
	switch s.collapsed {
	case -1:
		lw = lMin
	case 1:
		lw = avail - tMin
	default:
		lw = float32(float64(avail) * s.Offset)
	}
	lw = min(max(lw, lMin), max(avail-tMin, lMin))
	return lw, avail - lw
}

type panelSplitRenderer struct{ s *panelSplit }

func (r *panelSplitRenderer) Layout(size fyne.Size) {
	s := r.s
	lw, tw := s.lengths(size.Width)
	th := s.thickness()
	s.leading.Move(fyne.NewPos(0, 0))
	s.leading.Resize(fyne.NewSize(lw, size.Height))
	s.div.Move(fyne.NewPos(lw, 0))
	s.div.Resize(fyne.NewSize(th, size.Height))
	s.trailing.Move(fyne.NewPos(lw+th, 0))
	s.trailing.Resize(fyne.NewSize(tw, size.Height))
}

func (r *panelSplitRenderer) MinSize() fyne.Size {
	l, t := r.s.leading.MinSize(), r.s.trailing.MinSize()
	return fyne.NewSize(l.Width+t.Width+r.s.thickness(), max(l.Height, t.Height))
}

func (r *panelSplitRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.s.leading, r.s.trailing, r.s.div}
}

func (r *panelSplitRenderer) Refresh() {
	r.Layout(r.s.Size())
	r.s.div.Refresh()
	canvas.Refresh(r.s)
}

func (r *panelSplitRenderer) Destroy() {}

// splitDivider è il divisore: si trascina e risponde al doppio click.
type splitDivider struct {
	widget.BaseWidget
	split   *panelSplit
	hovered bool
	dragX   float32 // posizione del divisore durante il trascinamento
	drag    bool
}

func (d *splitDivider) Cursor() desktop.Cursor {
	if d.split.collapsed != 0 {
		return desktop.PointerCursor // si riapre con il doppio click
	}
	return desktop.HResizeCursor
}

func (d *splitDivider) Tapped(*fyne.PointEvent) {}

func (d *splitDivider) DoubleTapped(*fyne.PointEvent) {
	if d.split.onToggle != nil {
		d.split.onToggle()
	}
}

func (d *splitDivider) Dragged(e *fyne.DragEvent) {
	s := d.split
	if s.collapsed != 0 {
		return
	}
	if !d.drag {
		d.drag, d.dragX = true, d.Position().X
	}
	d.dragX += e.Dragged.DX
	avail := float64(s.Size().Width - s.thickness())
	if avail <= 0 {
		return
	}
	lo := float64(s.leading.MinSize().Width) / avail
	hi := 1 - float64(s.trailing.MinSize().Width)/avail
	s.Offset = min(max(float64(d.dragX)/avail, lo), max(hi, lo))
	s.Refresh()
}

func (d *splitDivider) DragEnd() { d.drag = false }

func (d *splitDivider) MouseIn(*desktop.MouseEvent)    { d.hovered = true; d.Refresh() }
func (d *splitDivider) MouseMoved(*desktop.MouseEvent) {}
func (d *splitDivider) MouseOut()                      { d.hovered = false; d.Refresh() }

func (d *splitDivider) CreateRenderer() fyne.WidgetRenderer {
	r := &dividerRenderer{d: d, bg: canvas.NewRectangle(nil), handle: canvas.NewRectangle(nil)}
	r.Refresh()
	return r
}

type dividerRenderer struct {
	d          *splitDivider
	bg, handle *canvas.Rectangle
}

func (r *dividerRenderer) Layout(size fyne.Size) {
	th := r.d.Theme()
	r.bg.Resize(size)
	w := th.Size(theme.SizeNameSeparatorThickness)
	h := th.Size(theme.SizeNamePadding) * 4
	r.handle.Move(fyne.NewPos((size.Width-w)/2, (size.Height-h)/2))
	r.handle.Resize(fyne.NewSize(w, h))
}

func (r *dividerRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.d.split.thickness(), r.d.Theme().Size(theme.SizeNamePadding)*6)
}

func (r *dividerRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.bg, r.handle} }

func (r *dividerRenderer) Refresh() {
	th := r.d.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	if r.d.hovered {
		r.bg.FillColor = th.Color(theme.ColorNameHover, v)
	} else {
		r.bg.FillColor = th.Color(theme.ColorNameShadow, v)
	}
	r.handle.FillColor = th.Color(theme.ColorNameForeground, v)
	r.Layout(r.d.Size())
	r.bg.Refresh()
	r.handle.Refresh()
}

func (r *dividerRenderer) Destroy() {}
