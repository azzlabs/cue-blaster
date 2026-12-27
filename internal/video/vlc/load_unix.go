//go:build (linux || freebsd) && !android

package vlc

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

const drawableSymbol = "libvlc_media_player_set_xwindow"

// openLibrary carica la libVLC di sistema (pacchetto libvlc5) o quella
// della cartella indicata.
func openLibrary(dir string) (uintptr, string, error) {
	candidates := []string{"libvlc.so.5", "libvlc.so"}
	if dir != "" {
		candidates = append([]string{filepath.Join(dir, "libvlc.so.5")}, candidates...)
	}
	var lastErr error
	for _, c := range candidates {
		h, err := purego.Dlopen(c, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return h, c, nil
		}
		lastErr = err
	}
	return 0, "", lastErr
}

// Drawable restituisce l'ID della finestra X11. Su Wayland senza XWayland
// libVLC 3 non può disegnare nella finestra.
func Drawable(ctx any) (uintptr, error) {
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return 0, i18n.Errorf("err.vlc_x11", ctx)
	}
	return xc.WindowHandle, nil
}
