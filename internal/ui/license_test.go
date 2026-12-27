package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// The License window shows the GPL and the third-party notices in two tabs;
// reopening it brings the same window to the front.
func TestLicenseWindow(t *testing.T) {
	a := test.NewTempApp(t)
	m := &MainWindow{app: a}
	m.openLicense()
	w := m.licenseWin
	if w == nil {
		t.Fatal("window not created")
	}
	m.openLicense()
	if m.licenseWin != w {
		t.Fatal("a second window was created")
	}
	border := w.Content().(*fyne.Container)
	var tabs *container.AppTabs
	for _, o := range border.Objects {
		if x, ok := o.(*container.AppTabs); ok {
			tabs = x
		}
	}
	if tabs == nil || len(tabs.Items) != 2 {
		t.Fatalf("tabs: %v", tabs)
	}
	text := func(i int) string { return tabs.Items[i].Content.(*container.Scroll).Content.(*widget.Label).Text }
	gpl, notices := text(0), text(1)
	if !strings.Contains(gpl, "GNU GENERAL PUBLIC LICENSE") || !strings.Contains(gpl, "Version 3, 29 June 2007") {
		t.Fatal("GPL text missing")
	}
	for _, want := range []string{"fyne.io/fyne/v2", "Go standard library", "jQuery", "libVLC"} {
		if !strings.Contains(notices, want) {
			t.Errorf("notices without %q", want)
		}
	}
}
