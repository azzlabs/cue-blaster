package winctl

import (
	"fmt"
	"unsafe"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego/objc"
)

// nsRect ha la stessa disposizione in memoria di NSRect/CGRect.
type nsRect struct{ X, Y, W, H float64 }

const (
	styleTitled      = 1 << 0
	styleClosable    = 1 << 1
	styleMiniaturize = 1 << 2
	styleResizable   = 1 << 3
)

var sel = objc.RegisterName

func nsWindow(ctx any) (objc.ID, error) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return 0, fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	return objc.ID(mc.NSWindow), nil
}

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[*byte](s, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// primaryHeight è l'altezza dello schermo principale: AppKit ha l'origine in
// basso a sinistra, qui si usa quella in alto a sinistra.
func primaryHeight() float64 {
	arr := objc.ID(objc.GetClass("NSScreen")).Send(sel("screens"))
	if objc.Send[uint64](arr, sel("count")) == 0 {
		return 0
	}
	return objc.Send[nsRect](arr.Send(sel("objectAtIndex:"), uint64(0)), sel("frame")).H
}

func toTop(f nsRect, ph float64) Rect {
	return Rect{X: int(f.X), Y: int(ph - f.Y - f.H), W: int(f.W), H: int(f.H)}
}

func fromTop(r Rect, ph float64) nsRect {
	return nsRect{X: float64(r.X), Y: ph - float64(r.Y) - float64(r.H), W: float64(r.W), H: float64(r.H)}
}

// Screens elenca gli schermi (il primo è il principale).
func Screens() ([]Screen, error) {
	arr := objc.ID(objc.GetClass("NSScreen")).Send(sel("screens"))
	n := objc.Send[uint64](arr, sel("count"))
	ph := primaryHeight()
	out := make([]Screen, 0, n)
	for i := range n {
		s := arr.Send(sel("objectAtIndex:"), i)
		out = append(out, Screen{
			Name:    goString(s.Send(sel("localizedName"))),
			Bounds:  toTop(objc.Send[nsRect](s, sel("frame")), ph),
			Primary: i == 0,
		})
	}
	return out, nil
}

// Frame restituisce il rettangolo della finestra (bordi compresi).
func Frame(ctx any) (Rect, error) {
	w, err := nsWindow(ctx)
	if err != nil {
		return Rect{}, err
	}
	return toTop(objc.Send[nsRect](w, sel("frame")), primaryHeight()), nil
}

// SetFrame sposta e ridimensiona la finestra.
func SetFrame(ctx any, r Rect) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	w.Send(sel("setFrame:display:"), fromTop(r, primaryHeight()), true)
	return nil
}

// SetBorderless toglie o rimette titolo e bordi, mantenendo il rettangolo.
func SetBorderless(ctx any, on bool) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	mask := uint64(styleTitled | styleClosable | styleMiniaturize | styleResizable)
	if on {
		mask = 0
	}
	frame := objc.Send[nsRect](w, sel("frame"))
	w.Send(sel("setStyleMask:"), mask)
	w.Send(sel("setFrame:display:"), frame, true)
	return nil
}

// Raise porta la finestra davanti alle altre.
func Raise(ctx any) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	w.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	return nil
}

// Livelli delle finestre (NSWindowLevel).
const (
	levelNormal    = 0
	levelAboveMenu = 25 // NSMainMenuWindowLevel + 1: sopra barra dei menu e Dock
)

// SetFullscreen mette la finestra a tutto schermo su screen senza usare il
// tutto schermo nativo (che crea uno Space, anima e può oscurare gli altri
// schermi): senza bordi, grande quanto lo schermo, sopra la barra dei menu.
// Da off il chiamante rimette bordi e posizione.
func SetFullscreen(ctx any, on bool, screen Rect) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	if !on {
		w.Send(sel("setLevel:"), int64(levelNormal))
		return nil
	}
	w.Send(sel("setStyleMask:"), uint64(0))
	w.Send(sel("setLevel:"), int64(levelAboveMenu))
	w.Send(sel("setFrame:display:"), fromTop(screen, primaryHeight()), true)
	w.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	return nil
}

// ---------------------------------------------------------------- vista del video

const (
	resizeWidth  = 1 << 1 // NSViewWidthSizable
	resizeHeight = 1 << 4 // NSViewHeightSizable
)

func newView(frame nsRect) objc.ID {
	return objc.ID(objc.GetClass("NSView")).Send(sel("alloc")).Send(sel("initWithFrame:"), frame)
}

// NewVideoView crea la vista del video nella content view della finestra.
func NewVideoView(ctx any) (*VideoView, error) {
	w, err := nsWindow(ctx)
	if err != nil {
		return nil, err
	}
	content := w.Send(sel("contentView"))
	if content == 0 {
		return nil, fmt.Errorf("contentView nulla")
	}
	bounds := objc.Send[nsRect](content, sel("bounds"))
	c := newView(bounds)
	c.Send(sel("setWantsLayer:"), true)
	layer := c.Send(sel("layer"))
	black := objc.ID(objc.GetClass("NSColor")).Send(sel("blackColor"))
	layer.Send(sel("setBackgroundColor:"), black.Send(sel("CGColor")))
	layer.Send(sel("setMasksToBounds:"), true)
	if objc.Send[bool](c, sel("respondsToSelector:"), sel("setClipsToBounds:")) {
		c.Send(sel("setClipsToBounds:"), true) // macOS 14+: le viste non tagliano più da sole
	}
	c.Send(sel("setAutoresizingMask:"), uint64(resizeWidth|resizeHeight))
	c.Send(sel("setHidden:"), true)
	content.Send(sel("addSubview:"), c)
	v := newView(bounds)
	c.Send(sel("addSubview:"), v)
	v2 := newView(bounds) // sopra la prima: aggiunta dopo
	v2.Send(sel("setAlphaValue:"), 0.0)
	c.Send(sel("addSubview:"), v2)
	return &VideoView{parent: uintptr(content), container: uintptr(c), video: uintptr(v), video2: uintptr(v2), w: 1, h: 1}, nil
}

func (v *VideoView) place() {
	c := objc.ID(v.container)
	b := objc.Send[nsRect](c, sel("bounds"))
	// AppKit ha l'origine in basso a sinistra.
	f := nsRect{X: v.x * b.W, Y: (1 - v.y - v.h) * b.H, W: v.w * b.W, H: v.h * b.H}
	objc.ID(v.video).Send(sel("setFrame:"), f)
	objc.ID(v.video2).Send(sel("setFrame:"), f)
}

func (v *VideoView) show(on bool) { objc.ID(v.container).Send(sel("setHidden:"), !on) }

func (v *VideoView) destroy() {
	c := objc.ID(v.container)
	c.Send(sel("removeFromSuperview"))
	objc.ID(v.video).Send(sel("release"))
	objc.ID(v.video2).Send(sel("release"))
	c.Send(sel("release"))
}

// Fades: su macOS l'opacità della vista funziona (viste con layer).
const Fades = true

func (v *VideoView) opacity(a float64) { objc.ID(v.video).Send(sel("setAlphaValue:"), a) }

func (v *VideoView) opacity2(a float64) { objc.ID(v.video2).Send(sel("setAlphaValue:"), a) }
