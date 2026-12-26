package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

func openLibVLC(dir string) (uintptr, string, error) {
	dirs := []string{dir, `C:\Program Files\VideoLAN\VLC`, `C:\Program Files (x86)\VideoLAN\VLC`}
	setDllDir := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDllDirectoryW")
	var lastErr error
	for _, d := range dirs {
		if d == "" {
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
		return uintptr(h), d, nil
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
	}{{&v.SetHWND, "libvlc_media_player_set_hwnd"}}
}

func (p *player) attach(ctx any) error {
	wc, ok := ctx.(driver.WindowsWindowContext)
	if !ok || wc.HWND == 0 {
		return fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	p.lib.SetHWND(p.mp, wc.HWND)
	return nil
}
