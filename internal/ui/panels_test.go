package ui

import (
	"image/color"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func fixedBox(w float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 10))
	return r
}

// Divider: offset respected, minimums respected, collapsed panel as wide
// as its strip; the double click calls onToggle.
func TestPanelSplit(t *testing.T) {
	test.NewTempApp(t)
	toggled := 0
	s := newPanelSplit(fixedBox(50), fixedBox(100), 0.5, 0, func() { toggled++ })
	th := s.thickness()
	if lw, tw := s.lengths(1000 + th); lw != 500 || tw != 500 {
		t.Fatalf("half: %v %v", lw, tw)
	}
	s.Offset = 0.01 // below the minimum of the first part
	if lw, _ := s.lengths(1000 + th); lw != 50 {
		t.Fatalf("minimum on the left: %v", lw)
	}
	s.Offset = 0.99 // beyond the minimum of the second part
	if _, tw := s.lengths(1000 + th); tw != 100 {
		t.Fatalf("minimum on the right: %v", tw)
	}
	s.collapsed = -1
	if lw, _ := s.lengths(1000 + th); lw != 50 {
		t.Fatalf("first part collapsed: %v", lw)
	}
	s.collapsed = 1
	if _, tw := s.lengths(1000 + th); tw != 100 {
		t.Fatalf("second part collapsed: %v", tw)
	}
	s.div.DoubleTapped(&fyne.PointEvent{})
	if toggled != 1 {
		t.Fatal("double click without effect")
	}
}

// The vertical text is rotated: taller than wide.
func TestRenderVertical(t *testing.T) {
	test.NewTempApp(t)
	img := renderVertical("Collections and outputs", 28, color.White)
	if img == nil {
		t.Fatal("no image")
	}
	if b := img.Bounds(); b.Dy() <= 3*b.Dx() {
		t.Fatalf("not vertical: %v", b)
	}
}

// The tooltip appears after the wait, next to the button and inside the window,
// and disappears when the mouse leaves.
func TestTooltip(t *testing.T) {
	test.NewTempApp(t)
	tips := newTooltips()
	b := widget.NewButton("X", nil)
	w := test.NewWindow(tips.wrap(container.NewVBox(container.NewHBox(b))))
	w.Resize(fyne.NewSize(300, 200))
	tips.show(b, "Hint", tipRight)
	if tips.box.Visible() {
		t.Fatal("before the wait it is not visible")
	}
	deadline := time.Now().Add(2 * time.Second)
	for !tips.box.Visible() {
		if time.Now().After(deadline) {
			t.Fatal("the tooltip does not appear")
		}
		time.Sleep(10 * time.Millisecond)
	}
	p, s := tips.box.Position(), tips.box.Size()
	if p.X < b.Size().Width || p.X+s.Width > 300 || p.Y < 0 || p.Y+s.Height > 200 {
		t.Fatalf("position %v size %v", p, s)
	}
	tips.hide(b)
	if tips.box.Visible() {
		t.Fatal("it does not disappear")
	}
}

// Dragging the divider moves the offset; when collapsed it cannot be dragged.
func TestPanelSplitDrag(t *testing.T) {
	test.NewTempApp(t)
	s := newPanelSplit(fixedBox(50), fixedBox(100), 0.5, 0, nil)
	w := test.NewWindow(s)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1000+s.thickness(), 100))
	s.div.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 100}})
	s.div.DragEnd()
	if s.Offset < 0.59 || s.Offset > 0.61 {
		t.Fatalf("offset after dragging: %v", s.Offset)
	}
	s.collapsed = -1
	s.div.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 100}})
	if s.Offset < 0.59 || s.Offset > 0.61 {
		t.Fatalf("collapsed, it cannot be dragged: %v", s.Offset)
	}
}

// Wheel on the compressor fields: field decimals, step and limits.
func TestWheelEntryDecimals(t *testing.T) {
	test.NewTempApp(t)
	var got string
	e := newWheelEntry(10, 10, 2000, func(_ []string, text string) bool { got = text; return true })
	e.decimals = 0
	e.bind([]string{"q"}, "150", "")
	w := test.NewWindow(container.NewVBox(e))
	w.Resize(fyne.NewSize(200, 100))
	test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, 2*wheelNotch)
	if got != "170" {
		t.Fatalf("release: %q", got)
	}
	test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, -1000*wheelNotch)
	if got != "10" {
		t.Fatalf("limit: %q", got)
	}
	e2 := newWheelEntry(1, -60, 0, func(_ []string, text string) bool { got = text; return true })
	e2.bind([]string{"q"}, "−12 dB", "") // threshold typed by hand with the typographic sign
	w2 := test.NewWindow(container.NewVBox(e2))
	w2.Resize(fyne.NewSize(200, 100))
	test.Scroll(w2.Canvas(), fyne.NewPos(20, 10), 0, wheelNotch)
	if got != "-11" {
		t.Fatalf("threshold: %q", got)
	}
}
