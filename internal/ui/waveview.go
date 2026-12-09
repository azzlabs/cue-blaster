package ui

import (
	"image"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
	"github.com/azzlabs/cue-blaster/internal/waveform"
)

const (
	waveHeight     = 84
	markerGrab     = 10 // px: distanza entro cui si afferra un marcatore
	markerMinGapPx = 2
)

// waveView disegna la forma d'onda di una cue con i marcatori di inizio e
// fine (trascinabili; Alt+click = inizio, Alt+Shift+click = fine) e la
// posizione di riproduzione.
type waveView struct {
	widget.BaseWidget

	peaks    waveform.Peaks
	hasPeaks bool
	duration float64
	start    float64
	end      float64 // fine effettiva (= duration se la cue arriva in fondo)
	playhead float64 // < 0 = nessuna

	locked bool // modalità scena: marcatori fermi
	drag   int  // 0 nessuno, 1 inizio, 2 fine, -1 trascinamento a vuoto
	dragT  float64

	// onPreview: durante il trascinamento; onCommit: valore scelto.
	onPreview func(end bool, t float64)
	onCommit  func(end bool, t float64)
}

func newWaveView() *waveView {
	w := &waveView{playhead: -1}
	w.ExtendBaseWidget(w)
	return w
}

// set imposta dati e marcatori (end ≤ 0 = fine del file).
func (w *waveView) set(peaks waveform.Peaks, ok bool, duration, start, end float64) {
	if end <= 0 || end > duration {
		end = duration
	}
	if w.drag > 0 { // non si tocca il marcatore che l'utente sta trascinando
		start, end = w.start, w.end
	}
	changed := ok != w.hasPeaks || duration != w.duration || start != w.start || end != w.end ||
		(ok && (peaks.Len() != w.peaks.Len() || (peaks.Len() > 0 && &peaks.Min[0] != &w.peaks.Min[0])))
	w.peaks, w.hasPeaks, w.duration, w.start, w.end = peaks, ok, duration, start, end
	if changed {
		w.Refresh()
	}
}

func (w *waveView) setPlayhead(t float64) {
	if t == w.playhead {
		return
	}
	w.playhead = t
	w.Refresh()
}

func (w *waveView) xOf(t float64, width float32) float32 {
	if w.duration <= 0 {
		return 0
	}
	return float32(t/w.duration) * width
}

func (w *waveView) tOf(x, width float32) float64 {
	if width <= 0 || w.duration <= 0 {
		return 0
	}
	return math.Min(math.Max(float64(x/width)*w.duration, 0), w.duration)
}

// ---------------------------------------------------------------- interazione

func (w *waveView) Dragged(e *fyne.DragEvent) {
	width := w.Size().Width
	if w.locked {
		return
	}
	if w.drag == 0 {
		from := e.Position.X - e.Dragged.DX
		ds := abs32(from - w.xOf(w.start, width))
		de := abs32(from - w.xOf(w.end, width))
		switch {
		case ds <= markerGrab && ds <= de:
			w.drag = 1
		case de <= markerGrab:
			w.drag = 2
		default:
			w.drag = -1
		}
	}
	if w.drag < 0 {
		return
	}
	t := w.tOf(e.Position.X, width)
	gap := w.duration * markerMinGapPx / float64(max(width, 1))
	if w.drag == 1 {
		t = math.Min(t, w.end-gap)
		w.start = t
	} else {
		t = math.Max(t, w.start+gap)
		w.end = t
	}
	w.dragT = t
	if w.onPreview != nil {
		w.onPreview(w.drag == 2, t)
	}
	w.Refresh()
}

func (w *waveView) DragEnd() {
	which, t := w.drag, w.dragT
	w.drag = 0
	if which > 0 && w.onCommit != nil {
		w.onCommit(which == 2, t)
	}
}

func (w *waveView) MouseDown(e *desktop.MouseEvent) {
	if w.locked || e.Modifier&fyne.KeyModifierAlt == 0 || w.duration <= 0 || w.onCommit == nil {
		return
	}
	t := w.tOf(e.Position.X, w.Size().Width)
	w.onCommit(e.Modifier&fyne.KeyModifierShift != 0, t)
}

func (w *waveView) MouseUp(*desktop.MouseEvent) {}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// ---------------------------------------------------------------- disegno

func (w *waveView) MinSize() fyne.Size { return fyne.NewSize(120, waveHeight) }

func (w *waveView) CreateRenderer() fyne.WidgetRenderer {
	r := &waveRenderer{w: w}
	r.bg = canvas.NewRectangle(color.NRGBA{0x10, 0x12, 0x16, 0xff})
	r.raster = canvas.NewRaster(r.draw)
	shade := color.NRGBA{0, 0, 0, 0xa0}
	r.left, r.right = canvas.NewRectangle(shade), canvas.NewRectangle(shade)
	r.startLine = canvas.NewRectangle(ColorPlaying)
	r.endLine = canvas.NewRectangle(ColorError)
	r.play = canvas.NewRectangle(color.NRGBA{0xff, 0xff, 0xff, 0xd0})
	r.msg = canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
	r.msg.Alignment = fyne.TextAlignCenter
	r.msg.TextSize = theme.TextSize() * 0.9
	return r
}

type waveRenderer struct {
	w                        *waveView
	bg                       *canvas.Rectangle
	raster                   *canvas.Raster
	left, right              *canvas.Rectangle
	startLine, endLine, play *canvas.Rectangle
	msg                      *canvas.Text
}

func (r *waveRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.raster, r.left, r.right, r.startLine, r.endLine, r.play, r.msg}
}

func (r *waveRenderer) MinSize() fyne.Size { return r.w.MinSize() }
func (r *waveRenderer) Destroy()           {}

func (r *waveRenderer) Layout(size fyne.Size) {
	w := r.w
	r.bg.Resize(size)
	r.raster.Resize(size)
	r.msg.Resize(size)
	r.msg.Move(fyne.NewPos(0, size.Height/2-r.msg.MinSize().Height/2))
	xs, xe := w.xOf(w.start, size.Width), w.xOf(w.end, size.Width)
	r.left.Move(fyne.NewPos(0, 0))
	r.left.Resize(fyne.NewSize(xs, size.Height))
	r.right.Move(fyne.NewPos(xe, 0))
	r.right.Resize(fyne.NewSize(max(size.Width-xe, 0), size.Height))
	r.startLine.Move(fyne.NewPos(xs-1, 0))
	r.startLine.Resize(fyne.NewSize(2, size.Height))
	r.endLine.Move(fyne.NewPos(xe-1, 0))
	r.endLine.Resize(fyne.NewSize(2, size.Height))
	if w.playhead >= 0 && w.duration > 0 {
		r.play.Show()
		r.play.Move(fyne.NewPos(w.xOf(w.playhead, size.Width)-0.5, 0))
		r.play.Resize(fyne.NewSize(1, size.Height))
	} else {
		r.play.Hide()
	}
}

func (r *waveRenderer) Refresh() {
	w := r.w
	switch {
	case w.duration <= 0:
		r.msg.Text = i18n.T("inspector.wave.unknown")
	case !w.hasPeaks:
		r.msg.Text = i18n.T("inspector.wave.computing")
	default:
		r.msg.Text = ""
	}
	show := w.duration > 0
	for _, o := range []fyne.CanvasObject{r.left, r.right, r.startLine, r.endLine} {
		if show {
			o.Show()
		} else {
			o.Hide()
		}
	}
	r.Layout(w.Size())
	r.msg.Refresh()
	r.raster.Refresh()
	canvas.Refresh(w)
}

// draw genera l'immagine della forma d'onda (in pixel reali).
func (r *waveRenderer) draw(width, height int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	p := r.w.peaks
	n := p.Len()
	if !r.w.hasPeaks || n == 0 || width <= 0 || height <= 0 {
		return img
	}
	col := color.NRGBA{0x4f, 0xa3, 0xe0, 0xff}
	// Si scala sul picco del file (i brani bassi restano leggibili), ma il
	// silenzio non diventa rumore a tutta altezza.
	peak := int8(1)
	for i := range n {
		peak = max(peak, p.Max[i], -max(p.Min[i], -127))
	}
	scale := 127 / max(float64(peak), 8)
	mid := float64(height-1) / 2
	for x := range width {
		b0 := x * n / width
		b1 := max((x+1)*n/width, b0+1)
		lo, hi := int8(127), int8(-127)
		for b := b0; b < min(b1, n); b++ {
			lo, hi = min(lo, p.Min[b]), max(hi, p.Max[b])
		}
		if lo > hi {
			continue
		}
		y0 := int(math.Round(mid - float64(hi)*scale/127*mid))
		y1 := int(math.Round(mid - float64(lo)*scale/127*mid))
		for y := max(y0, 0); y <= min(y1, height-1); y++ {
			img.SetNRGBA(x, y, col)
		}
	}
	return img
}
