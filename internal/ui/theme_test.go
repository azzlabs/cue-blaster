package ui

import (
	"testing"

	"fyne.io/fyne/v2/theme"
)

// The app theme knows the section title size even without
// the inspector override, which Fyne forgets when it frees a renderer:
// with 0 the title would disappear.
func TestSectionSizeWithoutOverride(t *testing.T) {
	for _, light := range []bool{false, true} {
		th := ThemeFor(light)
		if got, want := th.Size(sizeNameSection), th.Size(theme.SizeNameText)+3; got != want {
			t.Fatalf("titolo di sezione: %v, atteso %v", got, want)
		}
	}
}
