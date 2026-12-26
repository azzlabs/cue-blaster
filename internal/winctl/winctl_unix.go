//go:build (linux || freebsd) && !android

package winctl

import (
	"fmt"
	"sync"
	"unsafe"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego"
)

// X11 caricata a runtime con purego (libX11, libXrandr): su Wayland senza
// XWayland le funzioni restituiscono ErrUnsupported.

type xlib struct {
	dpy                  uintptr
	root                 uintptr
	openDisplay          func(name uintptr) uintptr
	defaultRootWindow    func(dpy uintptr) uintptr
	internAtom           func(dpy uintptr, name string, onlyIfExists int32) uintptr
	getAtomName          func(dpy, atom uintptr) *byte
	free                 func(p unsafe.Pointer) int32
	flush                func(dpy uintptr) int32
	moveResize           func(dpy, win uintptr, x, y int32, w, h uint32) int32
	translateCoordinates func(dpy, src, dst uintptr, x, y int32, dx, dy *int32, child *uintptr) int32
	getGeometry          func(dpy, win uintptr, root *uintptr, x, y *int32, w, h, border, depth *uint32) int32
	changeProperty       func(dpy, win, prop, typ uintptr, format, mode int32, data unsafe.Pointer, n int32) int32
	raiseWindow          func(dpy, win uintptr) int32
	sendEvent            func(dpy, win uintptr, propagate int32, mask int64, ev unsafe.Pointer) int32
	createSimpleWindow   func(dpy, parent uintptr, x, y int32, w, h, border uint32, borderPx, bgPx uint64) uintptr
	destroyWindow        func(dpy, win uintptr) int32
	mapWindow            func(dpy, win uintptr) int32
	unmapWindow          func(dpy, win uintptr) int32
	getMonitors          func(dpy, win uintptr, active int32, n *int32) *xrrMonitorInfo
	freeMonitors         func(p *xrrMonitorInfo)
}

var (
	xOnce sync.Once
	x     *xlib
	xErr  error
)

func loadX() (*xlib, error) {
	xOnce.Do(func() {
		l := &xlib{}
		h, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			xErr = fmt.Errorf("%w: libX11 (%w)", ErrUnsupported, err)
			return
		}
		hr, err := purego.Dlopen("libXrandr.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			xErr = fmt.Errorf("%w: libXrandr (%w)", ErrUnsupported, err)
			return
		}
		purego.RegisterLibFunc(&l.openDisplay, h, "XOpenDisplay")
		purego.RegisterLibFunc(&l.defaultRootWindow, h, "XDefaultRootWindow")
		purego.RegisterLibFunc(&l.internAtom, h, "XInternAtom")
		purego.RegisterLibFunc(&l.getAtomName, h, "XGetAtomName")
		purego.RegisterLibFunc(&l.free, h, "XFree")
		purego.RegisterLibFunc(&l.flush, h, "XFlush")
		purego.RegisterLibFunc(&l.moveResize, h, "XMoveResizeWindow")
		purego.RegisterLibFunc(&l.translateCoordinates, h, "XTranslateCoordinates")
		purego.RegisterLibFunc(&l.getGeometry, h, "XGetGeometry")
		purego.RegisterLibFunc(&l.changeProperty, h, "XChangeProperty")
		purego.RegisterLibFunc(&l.raiseWindow, h, "XRaiseWindow")
		purego.RegisterLibFunc(&l.sendEvent, h, "XSendEvent")
		purego.RegisterLibFunc(&l.createSimpleWindow, h, "XCreateSimpleWindow")
		purego.RegisterLibFunc(&l.destroyWindow, h, "XDestroyWindow")
		purego.RegisterLibFunc(&l.mapWindow, h, "XMapWindow")
		purego.RegisterLibFunc(&l.unmapWindow, h, "XUnmapWindow")
		purego.RegisterLibFunc(&l.getMonitors, hr, "XRRGetMonitors")
		purego.RegisterLibFunc(&l.freeMonitors, hr, "XRRFreeMonitors")
		l.dpy = l.openDisplay(0)
		if l.dpy == 0 {
			xErr = fmt.Errorf("%w: display X11 non disponibile (Wayland senza XWayland?)", ErrUnsupported)
			return
		}
		l.root = l.defaultRootWindow(l.dpy)
		x = l
	})
	return x, xErr
}

func xwin(ctx any) (*xlib, uintptr, error) {
	l, err := loadX()
	if err != nil {
		return nil, 0, err
	}
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return nil, 0, fmt.Errorf("%w: finestra non X11 (%T)", ErrUnsupported, ctx)
	}
	return l, xc.WindowHandle, nil
}

// xrrMonitorInfo è XRRMonitorInfo (64 bit).
type xrrMonitorInfo struct {
	Name                uintptr
	Primary, Automatic  int32
	NOutput             int32
	X, Y, Width, Height int32
	MWidth, MHeight     int32
	_                   int32
	Outputs             uintptr
}

func cString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Screens elenca i monitor (XRandR).
func Screens() ([]Screen, error) {
	l, err := loadX()
	if err != nil {
		return nil, err
	}
	var n int32
	p := l.getMonitors(l.dpy, l.root, 1, &n)
	if p == nil {
		return nil, fmt.Errorf("XRRGetMonitors fallita")
	}
	defer l.freeMonitors(p)
	mons := unsafe.Slice(p, n)
	out := make([]Screen, 0, n)
	for _, m := range mons {
		name := ""
		if a := l.getAtomName(l.dpy, m.Name); a != nil {
			name = cString(a)
			l.free(unsafe.Pointer(a))
		}
		out = append(out, Screen{Name: name, Bounds: Rect{X: int(m.X), Y: int(m.Y), W: int(m.Width), H: int(m.Height)},
			Primary: m.Primary != 0})
	}
	return out, nil
}

// Frame restituisce il rettangolo della finestra (area client).
func Frame(ctx any) (Rect, error) {
	l, w, err := xwin(ctx)
	if err != nil {
		return Rect{}, err
	}
	var root uintptr
	var gx, gy int32
	var gw, gh, border, depth uint32
	if l.getGeometry(l.dpy, w, &root, &gx, &gy, &gw, &gh, &border, &depth) == 0 {
		return Rect{}, fmt.Errorf("XGetGeometry fallita")
	}
	var ax, ay int32
	var child uintptr
	l.translateCoordinates(l.dpy, w, l.root, 0, 0, &ax, &ay, &child)
	return Rect{X: int(ax), Y: int(ay), W: int(gw), H: int(gh)}, nil
}

// SetFrame sposta e ridimensiona la finestra.
func SetFrame(ctx any, r Rect) error {
	l, w, err := xwin(ctx)
	if err != nil {
		return err
	}
	l.moveResize(l.dpy, w, int32(r.X), int32(r.Y), uint32(r.W), uint32(r.H))
	l.flush(l.dpy)
	return nil
}

// SetBorderless toglie o rimette le decorazioni (_MOTIF_WM_HINTS).
func SetBorderless(ctx any, on bool) error {
	l, w, err := xwin(ctx)
	if err != nil {
		return err
	}
	atom := l.internAtom(l.dpy, "_MOTIF_WM_HINTS", 0)
	decorations := int64(1)
	if on {
		decorations = 0
	}
	hints := [5]int64{2 /* MWM_HINTS_DECORATIONS */, 0, decorations, 0, 0}
	l.changeProperty(l.dpy, w, atom, atom, 32, 0 /* PropModeReplace */, unsafe.Pointer(&hints[0]), 5)
	l.flush(l.dpy)
	return nil
}

// Raise porta la finestra davanti alle altre.
func Raise(ctx any) error {
	l, w, err := xwin(ctx)
	if err != nil {
		return err
	}
	l.raiseWindow(l.dpy, w)
	l.flush(l.dpy)
	return nil
}

// SetFullscreen mette la finestra a tutto schermo su screen: senza
// decorazioni, grande quanto il monitor e con _NET_WM_STATE_FULLSCREEN per i
// window manager che lo gestiscono. Da off il chiamante rimette bordi e
// posizione.
func SetFullscreen(ctx any, on bool, screen Rect) error {
	l, w, err := xwin(ctx)
	if err != nil {
		return err
	}
	if on {
		if err := SetBorderless(ctx, true); err != nil {
			return err
		}
		l.moveResize(l.dpy, w, int32(screen.X), int32(screen.Y), uint32(screen.W), uint32(screen.H))
	}
	// ClientMessage _NET_WM_STATE (XClientMessageEvent, 64 bit, dentro un XEvent).
	var ev [24]int64
	ev[0] = 33 // ClientMessage
	ev[2] = 1  // send_event
	ev[3] = int64(l.dpy)
	ev[4] = int64(w)
	ev[5] = int64(l.internAtom(l.dpy, "_NET_WM_STATE", 0))
	ev[6] = 32 // format
	if on {
		ev[7] = 1 // _NET_WM_STATE_ADD
	}
	ev[8] = int64(l.internAtom(l.dpy, "_NET_WM_STATE_FULLSCREEN", 0))
	ev[10] = 1                 // sorgente: applicazione
	const mask = 1<<20 | 1<<19 // SubstructureRedirectMask | SubstructureNotifyMask
	l.sendEvent(l.dpy, l.root, 0, mask, unsafe.Pointer(&ev[0]))
	l.flush(l.dpy)
	return nil
}

// ---------------------------------------------------------------- vista del video

// NewVideoView crea la vista del video come sotto-finestre X11 (nere, senza
// eventi propri: i click arrivano alla finestra di Fyne).
func NewVideoView(ctx any) (*VideoView, error) {
	l, parent, err := xwin(ctx)
	if err != nil {
		return nil, err
	}
	const black = 0 // pixel nero sui visual TrueColor
	c := l.createSimpleWindow(l.dpy, parent, 0, 0, 1, 1, 0, black, black)
	if c == 0 {
		return nil, fmt.Errorf("XCreateSimpleWindow fallita")
	}
	v := l.createSimpleWindow(l.dpy, c, 0, 0, 1, 1, 0, black, black)
	if v == 0 {
		l.destroyWindow(l.dpy, c)
		return nil, fmt.Errorf("XCreateSimpleWindow fallita")
	}
	l.mapWindow(l.dpy, v)
	vv := &VideoView{parent: parent, container: c, video: v, w: 1, h: 1}
	vv.place()
	return vv, nil
}

func (v *VideoView) place() {
	l := x
	var root uintptr
	var gx, gy int32
	var gw, gh, border, depth uint32
	if l.getGeometry(l.dpy, v.parent, &root, &gx, &gy, &gw, &gh, &border, &depth) == 0 {
		return
	}
	pw, ph := float64(gw), float64(gh)
	l.moveResize(l.dpy, v.container, 0, 0, max(gw, 1), max(gh, 1))
	l.moveResize(l.dpy, v.video, int32(v.x*pw), int32(v.y*ph), uint32(max(v.w*pw, 1)), uint32(max(v.h*ph, 1)))
	l.flush(l.dpy)
}

func (v *VideoView) show(on bool) {
	if on {
		x.mapWindow(x.dpy, v.container)
	} else {
		x.unmapWindow(x.dpy, v.container)
	}
	x.flush(x.dpy)
}

func (v *VideoView) destroy() {
	x.destroyWindow(x.dpy, v.container) // distrugge anche la figlia
	x.flush(x.dpy)
}

// Fades: le sotto-finestre X11 non hanno opacità: la dissolvenza la fa libVLC.
const Fades = false

func (v *VideoView) opacity(float64) {}

// opacity2: la seconda vista non c'è (video2 = 0).
func (v *VideoView) opacity2(float64) {}
