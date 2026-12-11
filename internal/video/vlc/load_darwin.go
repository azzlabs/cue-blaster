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

// openLibrary cerca libVLC: dentro il pacchetto dell'app
// (Contents/Frameworks), nella cartella indicata, nell'app VLC.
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
		// libvlc.dylib cerca libvlccore tramite @rpath senza dichiarare un
		// LC_RPATH: si carica prima libvlccore, così dyld la trova già in memoria.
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

// setPluginPath indica a libVLC dove sono i plugin: accanto alla libreria
// (pacchetto dell'app) o nella cartella sopra (VLC.app/Contents/MacOS).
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

// Drawable restituisce la vista in cui libVLC disegna: la content view della
// NSWindow della finestra Fyne (ctx da driver.NativeWindow.RunNative).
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
