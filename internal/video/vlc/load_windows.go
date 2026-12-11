package vlc

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

const drawableSymbol = "libvlc_media_player_set_hwnd"

// openLibrary cerca libvlc.dll: accanto all'exe (pacchetto), nella cartella
// indicata, nell'installazione di VLC.
func openLibrary(dir string) (uintptr, string, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe), filepath.Join(filepath.Dir(exe), "vlc"))
	}
	dirs = append(dirs, dir, `C:\Program Files\VideoLAN\VLC`, `C:\Program Files (x86)\VideoLAN\VLC`)
	setDllDir := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDllDirectoryW")
	var lastErr error = fmt.Errorf("nessuna cartella")
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "libvlc.dll")); err != nil {
			continue
		}
		// libvlc.dll dipende da libvlccore.dll nella stessa cartella.
		p, _ := syscall.UTF16PtrFromString(d)
		_, _, _ = setDllDir.Call(uintptr(unsafe.Pointer(p)))
		h, err := syscall.LoadLibrary(filepath.Join(d, "libvlc.dll"))
		if err != nil {
			lastErr = err
			continue
		}
		if os.Getenv("VLC_PLUGIN_PATH") == "" {
			if _, err := os.Stat(filepath.Join(d, "plugins")); err == nil {
				_ = os.Setenv("VLC_PLUGIN_PATH", filepath.Join(d, "plugins"))
			}
		}
		return uintptr(h), d, nil
	}
	return 0, "", lastErr
}

// Drawable restituisce l'HWND della finestra Fyne.
func Drawable(ctx any) (uintptr, error) {
	wc, ok := ctx.(driver.WindowsWindowContext)
	if !ok || wc.HWND == 0 {
		return 0, fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	return wc.HWND, nil
}
