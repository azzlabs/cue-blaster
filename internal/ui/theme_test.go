package ui

import (
	"testing"

	"fyne.io/fyne/v2/theme"
)

// Il tema dell'app conosce la dimensione dei titoli di sezione anche senza
// l'override dell'inspector, che Fyne dimentica quando libera un renderer:
// con 0 il titolo sparirebbe.
func TestSectionSizeWithoutOverride(t *testing.T) {
	for _, light := range []bool{false, true} {
		th := ThemeFor(light)
		if got, want := th.Size(sizeNameSection), th.Size(theme.SizeNameText)+3; got != want {
			t.Fatalf("titolo di sezione: %v, atteso %v", got, want)
		}
	}
}
