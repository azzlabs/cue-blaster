package ui

import (
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/azzlabs/cue-blaster/internal/video"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
	"github.com/azzlabs/cue-blaster/internal/winctl"
)

// DevVideoReport writes the state of the output windows to the log and saves a
// snapshot of each player's frame in dir (development only: it is used to
// check the video without being able to capture the screen).
func (m *MainWindow) DevVideoReport(dir string) {
	o := m.outputs
	scr, _ := winctl.Screens()
	slog.Info("dev video: screens", "screens", fmt.Sprint(scr))
	devNativeWindows()
	for id, w := range o.wins {
		var r winctl.Rect
		var err error
		w.native(func(ctx any) { r, err = winctl.Frame(ctx) })
		slog.Info("dev video: window", "id", id, "title", w.title, "open", w.open, "full", w.full,
			"frame", fmt.Sprint(r), "err", err)
	}
	o.mgr.Debug(func(id, cue string, phase int, bright float64, r video.Renderer) {
		attrs := []any{"id", id, "cue", cue, "phase", phase, "brightness", bright}
		if p, ok := r.(*vlc.Player); ok {
			vw, vh := p.VideoSize()
			attrs = append(attrs, "state", p.State(), "video", fmt.Sprintf("%dx%d", vw, vh))
			if cue != "" {
				path := filepath.Join(dir, "snap-"+id+"-"+cue+".png")
				attrs = append(attrs, "snapshot", path, "snapErr", p.Snapshot(path, 480, 270))
			}
		}
		slog.Info("dev video: player", attrs...)
	})
}

// DevOutputTest tries the output window operations in sequence
// (development only, like the autotest of the M0 prototype).
func (m *MainWindow) DevOutputTest(dir string, step func(func())) {
	var w *outputWindow
	for _, x := range m.outputs.wins {
		w = x
	}
	if w == nil {
		slog.Warn("dev: no output window")
		return
	}
	report := func(what string) {
		var r winctl.Rect
		w.native(func(ctx any) { r, _ = winctl.Frame(ctx) })
		d := m.outputs.def(w.id)
		slog.Info("dev outputs: "+what, "frame", fmt.Sprint(r), "full", w.full, "saved", fmt.Sprint(d.Geometry),
			"screen", fmt.Sprint(d.Screen), "borderless", d.Borderless, "savedFull", d.Fullscreen, "dirty", m.snap.Dirty)
	}
	step(func() { report("initial") })
	step(func() { w.setBorderless(true); report("borderless") })
	step(func() { w.moveTo(1); report("screen 2") })
	step(func() { w.setFullscreen(true); report("fullscreen") })
	step(func() { m.DevVideoReport(dir) })
	step(func() { m.outputs.identify() })
	step(func() { w.setFullscreen(false); report("windowed") })
	step(func() { w.bringHere(); report("bring here") })
	step(func() { w.setBorderless(false); w.hide(); report("hidden") })
	step(func() { w.show(); report("reopened") })
}

// DevShowOutputsTab opens the "Video outputs" tab (development only).
func (m *MainWindow) DevShowOutputsTab() { m.showSidebarTab(1) }
