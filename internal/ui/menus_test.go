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
		t.Fatal("the signature of an unchanged menu must stay the same")
	}
	changes := []struct {
		name   string
		change func()
		undo   func()
	}{
		{"disabled", func() { a.Disabled = true }, func() { a.Disabled = false }},
		{"checked", func() { a.Checked = true }, func() { a.Checked = false }},
		{"label", func() { a.Label = "A2" }, func() { a.Label = "A" }},
		{"submenu", func() { sub.Items = append(sub.Items, fyne.NewMenuItem("y", nil)) }, func() { sub.Items = sub.Items[:1] }},
		{"submenu item", func() { sub.Items[0].Disabled = true }, func() { sub.Items[0].Disabled = false }},
	}
	for _, c := range changes {
		c.change()
		if menuSignature(mm) == base {
			t.Errorf("%s: the signature did not change", c.name)
		}
		c.undo()
		if menuSignature(mm) != base {
			t.Errorf("%s: with the change undone, the signature must go back to the previous one", c.name)
		}
	}
}
