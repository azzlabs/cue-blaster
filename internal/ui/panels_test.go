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

// Divisore: offset rispettato, minimi rispettati, pannello collassato largo
// quanto la sua striscia; il doppio click chiama onToggle.
func TestPanelSplit(t *testing.T) {
	test.NewTempApp(t)
	toggled := 0
	s := newPanelSplit(fixedBox(50), fixedBox(100), 0.5, 0, func() { toggled++ })
	th := s.thickness()
	if lw, tw := s.lengths(1000 + th); lw != 500 || tw != 500 {
		t.Fatalf("metà: %v %v", lw, tw)
	}
	s.Offset = 0.01 // sotto il minimo della prima parte
	if lw, _ := s.lengths(1000 + th); lw != 50 {
		t.Fatalf("minimo a sinistra: %v", lw)
	}
	s.Offset = 0.99 // oltre il minimo della seconda parte
	if _, tw := s.lengths(1000 + th); tw != 100 {
		t.Fatalf("minimo a destra: %v", tw)
	}
	s.collapsed = -1
	if lw, _ := s.lengths(1000 + th); lw != 50 {
		t.Fatalf("prima parte collassata: %v", lw)
	}
	s.collapsed = 1
	if _, tw := s.lengths(1000 + th); tw != 100 {
		t.Fatalf("seconda parte collassata: %v", tw)
	}
	s.div.DoubleTapped(&fyne.PointEvent{})
	if toggled != 1 {
		t.Fatal("doppio click senza effetto")
	}
}

// Il testo verticale è ruotato: più alto che largo.
func TestRenderVertical(t *testing.T) {
	test.NewTempApp(t)
	img := renderVertical("Collezioni e uscite", 28, color.White)
	if img == nil {
		t.Fatal("nessuna immagine")
	}
	if b := img.Bounds(); b.Dy() <= 3*b.Dx() {
		t.Fatalf("non è verticale: %v", b)
	}
}

// Il tooltip compare dopo l'attesa, accanto al pulsante e dentro la finestra,
// e sparisce uscendo con il mouse.
func TestTooltip(t *testing.T) {
	test.NewTempApp(t)
	tips := newTooltips()
	b := widget.NewButton("X", nil)
	w := test.NewWindow(tips.wrap(container.NewVBox(container.NewHBox(b))))
	w.Resize(fyne.NewSize(300, 200))
	tips.show(b, "Suggerimento", tipRight)
	if tips.box.Visible() {
		t.Fatal("prima dell'attesa non si vede")
	}
	deadline := time.Now().Add(2 * time.Second)
	for !tips.box.Visible() {
		if time.Now().After(deadline) {
			t.Fatal("il tooltip non compare")
		}
		time.Sleep(10 * time.Millisecond)
	}
	p, s := tips.box.Position(), tips.box.Size()
	if p.X < b.Size().Width || p.X+s.Width > 300 || p.Y < 0 || p.Y+s.Height > 200 {
		t.Fatalf("posizione %v dimensione %v", p, s)
	}
	tips.hide(b)
	if tips.box.Visible() {
		t.Fatal("non sparisce")
	}
}

// Trascinare il divisore sposta l'offset; da collassato non si trascina.
func TestPanelSplitDrag(t *testing.T) {
	test.NewTempApp(t)
	s := newPanelSplit(fixedBox(50), fixedBox(100), 0.5, 0, nil)
	w := test.NewWindow(s)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1000+s.thickness(), 100))
	s.div.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 100}})
	s.div.DragEnd()
	if s.Offset < 0.59 || s.Offset > 0.61 {
		t.Fatalf("offset dopo il trascinamento: %v", s.Offset)
	}
	s.collapsed = -1
	s.div.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 100}})
	if s.Offset < 0.59 || s.Offset > 0.61 {
		t.Fatalf("collassato non si trascina: %v", s.Offset)
	}
}

// Rotella sui campi del compressore: decimali del campo, passo e limiti.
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
		t.Fatalf("rilascio: %q", got)
	}
	test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, -1000*wheelNotch)
	if got != "10" {
		t.Fatalf("limite: %q", got)
	}
	e2 := newWheelEntry(1, -60, 0, func(_ []string, text string) bool { got = text; return true })
	e2.bind([]string{"q"}, "−12 dB", "") // soglia scritta a mano con il segno tipografico
	w2 := test.NewWindow(container.NewVBox(e2))
	w2.Resize(fyne.NewSize(200, 100))
	test.Scroll(w2.Canvas(), fyne.NewPos(20, 10), 0, wheelNotch)
	if got != "-11" {
		t.Fatalf("soglia: %q", got)
	}
}
