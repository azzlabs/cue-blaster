package ui

import (
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/azzlabs/cue-blaster/internal/video"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
	"github.com/azzlabs/cue-blaster/internal/winctl"
)

// DevVideoReport scrive nel log lo stato delle finestre di uscita e salva uno
// snapshot del fotogramma di ogni player in dir (solo sviluppo: serve a
// verificare il video senza poter catturare lo schermo).
func (m *MainWindow) DevVideoReport(dir string) {
	o := m.outputs
	scr, _ := winctl.Screens()
	slog.Info("dev video: schermi", "screens", fmt.Sprint(scr))
	devNativeWindows()
	for id, w := range o.wins {
		var r winctl.Rect
		var err error
		w.native(func(ctx any) { r, err = winctl.Frame(ctx) })
		slog.Info("dev video: finestra", "id", id, "titolo", w.win.Title(), "aperta", w.open, "full", w.full,
			"frame", fmt.Sprint(r), "err", err)
	}
	o.mgr.Debug(func(id, cue string, phase int, bright float64, r video.Renderer) {
		attrs := []any{"id", id, "cue", cue, "fase", phase, "luminosità", bright}
		if p, ok := r.(*vlc.Player); ok {
			vw, vh := p.VideoSize()
			attrs = append(attrs, "stato", p.State(), "video", fmt.Sprintf("%dx%d", vw, vh))
			if cue != "" {
				path := filepath.Join(dir, "snap-"+id+"-"+cue+".png")
				attrs = append(attrs, "snapshot", path, "snapErr", p.Snapshot(path, 480, 270))
			}
		}
		slog.Info("dev video: player", attrs...)
	})
}

// DevOutputTest prova in sequenza le operazioni sulle finestre di uscita
// (solo sviluppo, come l'autotest del prototipo di M0).
func (m *MainWindow) DevOutputTest(dir string, step func(func())) {
	var w *outputWindow
	for _, x := range m.outputs.wins {
		w = x
	}
	if w == nil {
		slog.Warn("dev: nessuna finestra di uscita")
		return
	}
	report := func(what string) {
		var r winctl.Rect
		w.native(func(ctx any) { r, _ = winctl.Frame(ctx) })
		d := m.outputs.def(w.id)
		slog.Info("dev uscite: "+what, "frame", fmt.Sprint(r), "full", w.full, "salvata", fmt.Sprint(d.Geometry),
			"schermo", fmt.Sprint(d.Screen), "senzaBordi", d.Borderless, "fullSalvato", d.Fullscreen, "modificato", m.snap.Dirty)
	}
	step(func() { report("iniziale") })
	step(func() { w.setBorderless(true); report("senza bordi") })
	step(func() { w.moveTo(1); report("schermo 2") })
	step(func() { w.setFullscreen(true); report("tutto schermo") })
	step(func() { m.DevVideoReport(dir) })
	step(func() { m.outputs.identify() })
	step(func() { w.setFullscreen(false); report("finestra") })
	step(func() { w.bringHere(); report("porta qui") })
	step(func() { w.setBorderless(false); w.hide(); report("nascosta") })
	step(func() { w.show(); report("riaperta") })
}

// DevShowOutputsTab apre la scheda "Uscite video" (solo sviluppo).
func (m *MainWindow) DevShowOutputsTab() { m.sideTabs.SelectIndex(1) }
