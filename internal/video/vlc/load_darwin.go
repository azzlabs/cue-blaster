package vlc

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const drawableSymbol = "libvlc_media_player_set_nsobject"

// openLibrary looks for libVLC: inside the app package
// (Contents/Frameworks), in the given folder, in the VLC app.
func openLibrary(dir string) (uintptr, string, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "Frameworks"))
	}
	dirs = append(dirs, dir, "/Applications/VLC.app/Contents/MacOS/lib")
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications/VLC.app/Contents/MacOS/lib"))
	}
	var lastErr error = fmt.Errorf("nessuna cartella")
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "libvlc.dylib")); err != nil {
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
		setPluginPath(d)
		return h, d, nil
	}
	return 0, "", lastErr
}

// setPluginPath tells libVLC where the plugins are: next to the library
// (app package) or in the folder above (VLC.app/Contents/MacOS).
func setPluginPath(libDir string) {
	if os.Getenv("VLC_PLUGIN_PATH") != "" {
		return
	}
	for _, p := range []string{filepath.Join(libDir, "plugins"), filepath.Join(filepath.Dir(libDir), "plugins")} {
		if _, err := os.Stat(p); err == nil {
			_ = os.Setenv("VLC_PLUGIN_PATH", p)
			return
		}
	}
}

// Drawable returns the view libVLC draws into: the content view of the
// NSWindow of the Fyne window (ctx from driver.NativeWindow.RunNative).
func Drawable(ctx any) (uintptr, error) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return 0, fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	view := objc.ID(mc.NSWindow).Send(objc.RegisterName("contentView"))
	if view == 0 {
		return 0, fmt.Errorf("contentView nulla")
	}
	return uintptr(view), nil
}
