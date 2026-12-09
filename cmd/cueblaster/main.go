// Comando cueblaster: avvia l'applicazione.
package main

import (
	"image/png"
	"log/slog"
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/azzlabs/cue-blaster/internal/ui"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// version viene impostata in compilazione: -ldflags "-X main.version=…".
var version = "dev"

const appID = "com.azzlabs.cueblaster"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	if err := i18n.SetLanguage(i18n.DefaultLanguage); err != nil {
		slog.Error("traduzioni", "err", err)
	}

	a := app.NewWithID(appID)
	a.Settings().SetTheme(ui.NewTheme())

	audio, err := ui.NewAudio(a.Preferences())
	if err != nil {
		slog.Error("sistema audio non disponibile", "err", err)
		os.Exit(1)
	}
	defer audio.Close()

	w := ui.NewMainWindow(a, audio, version)
	w.StartAudio()
	if os.Getenv("CUEBLASTER_AUDIOSTATS") != "" {
		audio.SetTestTone(true)
		go func() {
			for range time.Tick(2 * time.Second) {
				if s, ok := audio.Stats(); ok {
					slog.Info("audio", "chiamate", s.Callbacks, "frame", s.FramesLast, "intervallo_max", s.MaxInterval, "ritardi", s.Late, "mixer_max", s.MaxProcess)
				}
			}
		}()
	}
	if path := os.Getenv("CUEBLASTER_SCREENSHOT"); path != "" {
		go devScreenshot(w.Window(), path)
	}
	w.Window().ShowAndRun()
}

// devScreenshot salva un'immagine della finestra dopo 2 s ed esce. Serve in
// sviluppo per controllare il layout senza permessi di registrazione schermo.
func devScreenshot(w fyne.Window, path string) {
	time.Sleep(2 * time.Second)
	fyne.Do(func() {
		img := w.Canvas().Capture()
		f, err := os.Create(path)
		if err == nil {
			err = png.Encode(f, img)
			_ = f.Close()
		}
		if err != nil {
			slog.Error("screenshot", "err", err)
		}
		fyne.CurrentApp().Quit()
	})
}
