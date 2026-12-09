package main

import (
	"fmt"
	"unsafe"

	"fyne.io/fyne/v2/driver"
	"github.com/ebitengine/purego/objc"
)

// nsRect ha la stessa disposizione in memoria di NSRect/CGRect.
type nsRect struct{ X, Y, W, H float64 }

const styleTitledResizable = 1 | 2 | 4 | 8 // titled, closable, miniaturizable, resizable

var sel = objc.RegisterName

func nsWindow(ctx any) (objc.ID, error) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return 0, fmt.Errorf("finestra nativa non disponibile (%T)", ctx)
	}
	return objc.ID(mc.NSWindow), nil
}

func goString(nsString objc.ID) string {
	if nsString == 0 {
		return ""
	}
	p := objc.Send[*byte](nsString, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func listScreens() ([]screen, error) {
	arr := objc.ID(objc.GetClass("NSScreen")).Send(sel("screens"))
	n := objc.Send[uint64](arr, sel("count"))
	out := make([]screen, 0, n)
	for i := range n {
		s := arr.Send(sel("objectAtIndex:"), i)
		f := objc.Send[nsRect](s, sel("frame"))
		out = append(out, screen{
			Name: goString(s.Send(sel("localizedName"))),
			X:    f.X, Y: f.Y, W: f.W, H: f.H,
		})
	}
	return out, nil
}

func setBorderless(ctx any, on bool) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	mask := uint64(styleTitledResizable)
	if on {
		mask = 0
	}
	frame := objc.Send[nsRect](w, sel("frame"))
	w.Send(sel("setStyleMask:"), mask)
	w.Send(sel("setFrame:display:"), frame, true)
	return nil
}

func moveToScreen(ctx any, s screen, width, height float64) error {
	w, err := nsWindow(ctx)
	if err != nil {
		return err
	}
	r := nsRect{X: s.X + (s.W-width)/2, Y: s.Y + (s.H-height)/2, W: width, H: height}
	w.Send(sel("setFrame:display:"), r, true)
	w.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	return nil
}

// screenOf restituisce l'indice dello schermo che contiene il centro della finestra.
func screenOf(ctx any, screens []screen) (int, error) {
	w, err := nsWindow(ctx)
	if err != nil {
		return -1, err
	}
	f := objc.Send[nsRect](w, sel("frame"))
	cx, cy := f.X+f.W/2, f.Y+f.H/2
	for i, s := range screens {
		if cx >= s.X && cx < s.X+s.W && cy >= s.Y && cy < s.Y+s.H {
			return i, nil
		}
	}
	return 0, nil
}
