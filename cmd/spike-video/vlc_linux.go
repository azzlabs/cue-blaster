package main

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"
)

func openLibVLC(dir string) (uintptr, string, error) {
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
	return 0, "", fmt.Errorf("libVLC not found: %w", lastErr)
}

func platformSymbols(v *vlc) []struct {
	f    any
	name string
} {
	return []struct {
		f    any
		name string
	}{{&v.SetXWindow, "libvlc_media_player_set_xwindow"}}
}

func (p *player) attach(ctx any) error {
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return fmt.Errorf("X11 is required (XWayland too): context %T", ctx)
	}
	p.lib.SetXWindow(p.mp, uint32(xc.WindowHandle))
	return nil
}
