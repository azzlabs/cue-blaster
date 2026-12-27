package control

import (
	"os"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// I test controllano anche i testi dei messaggi: girano in italiano,
// qualunque sia la lingua del sistema.
func TestMain(m *testing.M) {
	if err := i18n.SetLanguage("it"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
