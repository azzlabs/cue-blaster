package ui

import (
	"log/slog"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// devNativeWindows elenca le NSWindow dell'app e le sottoviste della content
// view (per vedere se libVLC disegna dentro la finestra di uscita).
func devNativeWindows() {
	sel := objc.RegisterName
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	wins := app.Send(sel("windows"))
	n := objc.Send[uint64](wins, sel("count"))
	for i := range n {
		w := wins.Send(sel("objectAtIndex:"), i)
		title := nsString(w.Send(sel("title")))
		visible := objc.Send[bool](w, sel("isVisible"))
		view := w.Send(sel("contentView"))
		subs := view.Send(sel("subviews"))
		ns := objc.Send[uint64](subs, sel("count"))
		var classes []string
		for j := range ns {
			sv := subs.Send(sel("objectAtIndex:"), j)
			classes = append(classes, nsString(sv.Send(sel("className"))))
		}
		slog.Info("dev video: NSWindow", "titolo", title, "visibile", visible, "sottoviste", classes)
	}
}

func nsString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[*byte](s, objc.RegisterName("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
