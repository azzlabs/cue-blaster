package main

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func openLibVLC(dir string) (uintptr, string, error) {
	dirs := []string{dir, "/Applications/VLC.app/Contents/MacOS/lib"}
	var lastErr error
	for _, d := range dirs {
		if d == "" {
			continue
		}
		// libvlc.dylib looks for libvlccore through @rpath without declaring an
		// LC_RPATH: libvlccore is loaded first, so dyld already finds it in memory.
		if _, err := purego.Dlopen(filepath.Join(d, "libvlccore.dylib"), purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			lastErr = err
			continue
		}
		h, err := purego.Dlopen(filepath.Join(d, "libvlc.dylib"), purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			lastErr = err
			continue
		}
		plugins := filepath.Join(filepath.Dir(d), "plugins")
		if _, err := os.Stat(plugins); err == nil && os.Getenv("VLC_PLUGIN_PATH") == "" {
			_ = os.Setenv("VLC_PLUGIN_PATH", plugins)
		}
		return h, d, nil
	}
	return 0, "", fmt.Errorf("libVLC non trovata: %w", lastErr)
}

func platformSymbols(v *vlc) []struct {
	f    any
	name string
} {
	return []struct {
		f    any
		name string
	}{{&v.SetNSObject, "libvlc_media_player_set_nsobject"}}
}

// attach binds the player to the NSWindow content view.
func (p *player) attach(ctx any) error {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	view := objc.ID(mc.NSWindow).Send(objc.RegisterName("contentView"))
	if view == 0 {
		return fmt.Errorf("contentView nulla")
	}
	p.lib.SetNSObject(p.mp, uintptr(view))
	return nil
}
