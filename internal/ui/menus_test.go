package ui

import (
	"testing"

	"fyne.io/fyne/v2"
)

func TestMenuSignature(t *testing.T) {
	a := fyne.NewMenuItem("A", nil)
	sub := fyne.NewMenu("", fyne.NewMenuItem("x", nil))
	b := fyne.NewMenuItem("B", nil)
	b.ChildMenu = sub
	mm := fyne.NewMainMenu(fyne.NewMenu("M", a, fyne.NewMenuItemSeparator(), b))

	base := menuSignature(mm)
	if menuSignature(mm) != base {
		t.Fatal("la firma di un menu invariato deve restare uguale")
	}
	changes := []struct {
		name   string
		change func()
		undo   func()
	}{
		{"disabilitata", func() { a.Disabled = true }, func() { a.Disabled = false }},
		{"spuntata", func() { a.Checked = true }, func() { a.Checked = false }},
		{"etichetta", func() { a.Label = "A2" }, func() { a.Label = "A" }},
		{"sottomenu", func() { sub.Items = append(sub.Items, fyne.NewMenuItem("y", nil)) }, func() { sub.Items = sub.Items[:1] }},
		{"voce del sottomenu", func() { sub.Items[0].Disabled = true }, func() { sub.Items[0].Disabled = false }},
	}
	for _, c := range changes {
		c.change()
		if menuSignature(mm) == base {
			t.Errorf("%s: la firma non è cambiata", c.name)
		}
		c.undo()
		if menuSignature(mm) != base {
			t.Errorf("%s: annullata la modifica, la firma deve tornare quella di prima", c.name)
		}
	}
}
