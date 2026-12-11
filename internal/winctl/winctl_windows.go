package winctl

import (
	"fmt"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procEnumDisplayDevicesW = user32.NewProc("EnumDisplayDevicesW")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const (
	gwlStyle        = ^uintptr(15) // GWL_STYLE = -16
	wsCaption       = 0x00C00000
	wsThickFrame    = 0x00040000
	wsSysMenu       = 0x00080000
	wsMinimizeBox   = 0x00020000
	wsMaximizeBox   = 0x00010000
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpNoMove       = 0x0002
	swpNoSize       = 0x0001
	monitorPrimary  = 1
)

type winRect struct{ Left, Top, Right, Bottom int32 }

type monitorInfoEx struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
	Device  [32]uint16
}

type displayDevice struct {
	Size         uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

func hwnd(ctx any) (uintptr, error) {
	wc, ok := ctx.(driver.WindowsWindowContext)
	if !ok || wc.HWND == 0 {
		return 0, fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	return wc.HWND, nil
}

func rectOf(r winRect) Rect {
	return Rect{X: int(r.Left), Y: int(r.Top), W: int(r.Right - r.Left), H: int(r.Bottom - r.Top)}
}

// monitorName restituisce il nome leggibile del monitor (es. "DELL U2720Q"),
// o quello del dispositivo (\\.\DISPLAY1).
func monitorName(device [32]uint16) string {
	dd := displayDevice{Size: uint32(unsafe.Sizeof(displayDevice{}))}
	ok, _, _ := procEnumDisplayDevicesW.Call(uintptr(unsafe.Pointer(&device[0])), 0, uintptr(unsafe.Pointer(&dd)), 0)
	if ok != 0 {
		if s := syscall.UTF16ToString(dd.DeviceString[:]); s != "" {
			return s
		}
	}
	return syscall.UTF16ToString(device[:])
}

// Screens elenca i monitor.
func Screens() ([]Screen, error) {
	var out []Screen
	cb := syscall.NewCallback(func(mon, _ uintptr, _ uintptr, _ uintptr) uintptr {
		mi := monitorInfoEx{Size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
		if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			out = append(out, Screen{Name: monitorName(mi.Device), Bounds: rectOf(mi.Monitor),
				Primary: mi.Flags&monitorPrimary != 0})
		}
		return 1
	})
	if ok, _, err := procEnumDisplayMonitors.Call(0, 0, cb, 0); ok == 0 {
		return nil, fmt.Errorf("EnumDisplayMonitors: %v", err)
	}
	return out, nil
}

// Frame restituisce il rettangolo della finestra.
func Frame(ctx any) (Rect, error) {
	h, err := hwnd(ctx)
	if err != nil {
		return Rect{}, err
	}
	var r winRect
	if ok, _, err := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return Rect{}, fmt.Errorf("GetWindowRect: %v", err)
	}
	return rectOf(r), nil
}

// SetFrame sposta e ridimensiona la finestra.
func SetFrame(ctx any, r Rect) error {
	h, err := hwnd(ctx)
	if err != nil {
		return err
	}
	if ok, _, err := procSetWindowPos.Call(h, 0, uintptr(r.X), uintptr(r.Y), uintptr(r.W), uintptr(r.H),
		swpNoZOrder|swpNoActivate); ok == 0 {
		return fmt.Errorf("SetWindowPos: %v", err)
	}
	return nil
}

// SetBorderless toglie o rimette titolo e bordi.
func SetBorderless(ctx any, on bool) error {
	h, err := hwnd(ctx)
	if err != nil {
		return err
	}
	style, _, _ := procGetWindowLongPtrW.Call(h, gwlStyle)
	const deco = wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox
	if on {
		style &^= deco
	} else {
		style |= deco
	}
	procSetWindowLongPtrW.Call(h, gwlStyle, style)
	procSetWindowPos.Call(h, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	return nil
}

// Raise porta la finestra davanti alle altre.
func Raise(ctx any) error {
	h, err := hwnd(ctx)
	if err != nil {
		return err
	}
	procSetForegroundWindow.Call(h)
	return nil
}

// SetFullscreen mette la finestra a tutto schermo su screen: senza bordi e
// grande quanto il monitor (Windows la tratta come tutto schermo e nasconde
// la barra delle applicazioni). Da off il chiamante rimette bordi e posizione.
func SetFullscreen(ctx any, on bool, screen Rect) error {
	if !on {
		return nil
	}
	if err := SetBorderless(ctx, true); err != nil {
		return err
	}
	if err := SetFrame(ctx, screen); err != nil {
		return err
	}
	return Raise(ctx)
}
