package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

// La rotella regola il valore a passi e lo applica subito, nei limiti; con
// valori diversi (campo vuoto) non fa nulla.
func TestWheelEntry(t *testing.T) {
	test.NewTempApp(t)
	var got []string
	e := newWheelEntry(1, -100, 100, func(ids []string, text string) bool {
		got = append(got, ids[0]+"="+text)
		return true
	})
	e.bind([]string{"q"}, "10", "")
	// Come nell'inspector: dentro un contenitore scorrevole. La rotella
	// passa dallo smistamento di Fyne, che la dà all'oggetto più interno.
	w := test.NewWindow(container.NewVScroll(container.NewVBox(e)))
	w.Resize(fyne.NewSize(200, 200))
	scroll := func(dy float32) { test.Scroll(w.Canvas(), fyne.NewPos(20, 10), 0, dy) }
	scroll(2 * wheelNotch)
	scroll(wheelNotch / 2) // mezzo scatto (trackpad): si accumula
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
