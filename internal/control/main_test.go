package control

import (
	"os"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Tests also check message texts: they run in Italian,
// whatever the system language.
func TestMain(m *testing.M) {
	if err := i18n.SetLanguage("it"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
