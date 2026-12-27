package ui

import (
	"os"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// I test girano in italiano (testi e virgola decimale), qualunque sia la
// lingua del sistema.
func TestMain(m *testing.M) {
	if err := i18n.SetLanguage("it"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
