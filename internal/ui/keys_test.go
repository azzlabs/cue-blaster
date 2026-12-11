package ui

import (
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

func TestKeyActions(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	m := &MainWindow{app: a, win: a.NewWindow("")}
	m.initKeys()
	keys := map[string]bool{}
	for _, k := range i18n.Keys() {
		keys[k] = true
	}
	seen := map[keyBinding]string{}
	for _, act := range m.keys.actions {
		if !keys["action."+act.id] {
			t.Errorf("manca la traduzione action.%s", act.id)
		}
		if !keys["prefs.keys."+act.group] {
			t.Errorf("manca la traduzione prefs.keys.%s", act.group)
		}
		for _, b := range act.def {
			if other, ok := seen[b]; ok {
				t.Errorf("%s: %v già usata da %s", act.id, b, other)
			}
			seen[b] = act.id
			if slices.Contains(reservedKeys(), b) {
				t.Errorf("%s: %v è riservata", act.id, b)
			}
		}
	}
	for k := range keyLabels {
		if !keys[keyLabels[k]] {
			t.Errorf("manca la traduzione %s", keyLabels[k])
		}
	}
}

func TestKeyRemapPersists(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	m := &MainWindow{app: a, win: a.NewWindow("")}
	m.initKeys()
	// G al posto di Spazio per GO; S passa da stop cue a GO.
	g := kb(fyne.KeyS, 0)
	m.keys.set("go", &g)
	if m.keys.owner(g).id != "go" || len(m.keys.cur["stop_cue"]) != 0 {
		t.Fatalf("rimappatura: %v / %v", m.keys.cur["go"], m.keys.cur["stop_cue"])
	}
	m2 := &MainWindow{app: a, win: a.NewWindow("")}
	m2.initKeys()
	if !slices.Equal(m2.keys.cur["go"], []keyBinding{g}) || len(m2.keys.cur["stop_cue"]) != 0 {
		t.Fatalf("non salvata: %v / %v", m2.keys.cur["go"], m2.keys.cur["stop_cue"])
	}
	m2.keys.reset("")
	if m2.keys.owner(kb(fyne.KeySpace, 0)).id != "go" || m2.keys.owner(g).id != "stop_cue" {
		t.Fatal("ripristino di tutte")
	}
}
