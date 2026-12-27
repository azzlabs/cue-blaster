package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

// The wheel adjusts the value in steps and applies it immediately, within limits; with
// different values (empty field) it does nothing.
func TestWheelEntry(t *testing.T) {
	test.NewTempApp(t)
	var got []string
	e := newWheelEntry(1, -100, 100, func(ids []string, text string) bool {
		got = append(got, ids[0]+"="+text)
		return true
	})
	e.bind([]string{"q"}, "10", "")
	// As in the inspector: inside a scrollable container. The wheel
	// goes through Fyne's dispatching, which gives it to the innermost object.
	w := test.NewWindow(container.NewVScroll(container.NewVBox(e)))
	w.Resize(fyne.NewSize(200, 200))
	scroll := func(dy float32) { test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, dy) }
	scroll(2 * wheelNotch)
	scroll(wheelNotch / 2) // half a notch (trackpad): it accumulates
	scroll(wheelNotch / 2)
	if e.Text != "13" || len(got) != 2 || got[1] != "q=13" {
		t.Fatalf("su: %q %v", e.Text, got)
	}
	scroll(-200 * wheelNotch)
	if e.Text != "-100" {
		t.Fatalf("limite: %q", e.Text)
	}
	e.bind([]string{"q", "r"}, "", "valori diversi")
	n := len(got)
	scroll(wheelNotch)
	if len(got) != n || e.Text != "" {
		t.Fatalf("valori diversi: %q %v", e.Text, got[n:])
	}
}

// Volume sliders are adjusted with the wheel, snapped to the step
// grid, within limits; when disabled they ignore it.
func TestWheelSlider(t *testing.T) {
	test.NewTempApp(t)
	s := newWheelSlider(-60, 6, 0.5, 1)
	s.SetValue(-12.5)
	var got []float64
	s.OnChanged = func(v float64) { got = append(got, v) }
	w := test.NewWindow(container.NewVScroll(container.NewVBox(s)))
	w.Resize(fyne.NewSize(200, 200))
	scroll := func(dy float32) { test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, dy) }
	scroll(wheelNotch)
	if s.Value != -12 {
		t.Fatalf("da −12,5 un passo su: %v", s.Value)
	}
	scroll(-wheelNotch / 2)
	scroll(-wheelNotch / 2)
	scroll(-wheelNotch)
	if s.Value != -14 || len(got) != 3 {
		t.Fatalf("due passi giù: %v %v", s.Value, got)
	}
	scroll(100 * wheelNotch)
	if s.Value != 6 {
		t.Fatalf("limite: %v", s.Value)
	}
	s.Disable()
	scroll(-wheelNotch)
	if s.Value != 6 {
		t.Fatal("disattivato")
	}
}
