//go:build (linux || freebsd) && !android

package vlc

import (
	"path/filepath"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

const drawableSymbol = "libvlc_media_player_set_xwindow"

// openLibrary loads the system libVLC (libvlc5 package) or the one
// in the given folder.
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

// Drawable returns the X11 window ID. On Wayland without XWayland
// libVLC 3 cannot draw into the window.
func Drawable(ctx any) (uintptr, error) {
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return 0, i18n.Errorf("err.vlc_x11", ctx)
	}
	return xc.WindowHandle, nil
}
