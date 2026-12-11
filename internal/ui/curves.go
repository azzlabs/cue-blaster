package ui

import (
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// curvePlot è un piccolo grafico di una funzione: la curva del compressore
// (ingresso → uscita in dB) o la risposta dell'EQ (frequenza → dB).
type curvePlot struct {
	widget.BaseWidget
	xMin, xMax, yMin, yMax float64
	logX                   bool
	gridX, gridY           []float64 // righe della griglia
	labelsX                []plotLabel
	diagonal               bool // retta y = x (compressore: nessuna compressione)
	marker                 *float64
	fn                     func(x float64) float64
	dot                    *[2]float64 // punto dal vivo (nil = nascosto)
	height                 float32
}

type plotLabel struct {
	x    float64
	text string
}

const plotSegments = 80

func newCurvePlot(height float32) *curvePlot {
	p := &curvePlot{height: height}
	p.ExtendBaseWidget(p)
	return p
}

// newCompPlot è il grafico del compressore: −60…0 dBFS in ingresso.
func newCompPlot() *curvePlot {
	p := newCurvePlot(150)
	p.xMin, p.xMax, p.yMin, p.yMax = -60, 0, -60, 12
	p.gridX = []float64{-48, -36, -24, -12}
	p.gridY = []float64{-48, -36, -24, -12, 0}
	p.labelsX = []plotLabel{{-48, "−48"}, {-24, "−24"}, {-12, "−12"}}
	p.diagonal = true
	return p
}

// setComp mostra la curva statica del compressore c (con il makeup).
func (p *curvePlot) setComp(c dsp.CompParams) {
	p.fn = func(x float64) float64 { return dsp.CompCurveDB(c, x) }
	thr := c.ThresholdDB
	p.marker = &thr
	p.Refresh()
}

// newEQPlot è il grafico dell'EQ: 20 Hz … 20 kHz, ±15 dB.
func newEQPlot() *curvePlot {
	p := newCurvePlot(110)
	p.xMin, p.xMax, p.yMin, p.yMax = 20, 20000, -15, 15
	p.logX = true
	p.gridX = dsp.EQBands[:]
	p.gridY = []float64{-12, -6, 0, 6, 12}
	p.labelsX = []plotLabel{{63, "63"}, {250, "250"}, {1000, "1k"}, {4000, "4k"}, {16000, "16k"}}
	return p
}

// setEQ mostra la risposta dell'EQ con i guadagni g.
func (p *curvePlot) setEQ(g dsp.EQGains) {
	p.fn = func(f float64) float64 { return dsp.EQResponseDB(g, f) }
	p.Refresh()
}

// setDot sposta (o nasconde, con nil) il punto dal vivo.
func (p *curvePlot) setDot(d *[2]float64) {
	if (d == nil) == (p.dot == nil) && (d == nil || *d == *p.dot) {
		return
	}
	p.dot = d
	p.Refresh()
}

func (p *curvePlot) CreateRenderer() fyne.WidgetRenderer {
	r := &curveRenderer{p: p, bg: canvas.NewRectangle(color.Transparent)}
	r.bg.CornerRadius = 4
	r.dot = canvas.NewCircle(ColorFading)
	r.build()
	return r
}

type curveRenderer struct {
	p      *curvePlot
	bg     *canvas.Rectangle
	grid   []*canvas.Line
	diag   *canvas.Line
	marker *canvas.Line
	labels []*canvas.Text
	curve  []*canvas.Line
	dot    *canvas.Circle
}

func (r *curveRenderer) build() {
	p := r.p
	r.grid = r.grid[:0]
	for range len(p.gridX) + len(p.gridY) {
		r.grid = append(r.grid, canvas.NewLine(color.Transparent))
	}
	r.diag = canvas.NewLine(color.Transparent)
	r.marker = canvas.NewLine(color.Transparent)
	r.labels = r.labels[:0]
	for _, l := range p.labelsX {
		t := canvas.NewText(l.text, color.Transparent)
		t.TextSize = theme.CaptionTextSize()
		r.labels = append(r.labels, t)
	}
	r.curve = make([]*canvas.Line, plotSegments)
	for i := range r.curve {
		r.curve[i] = canvas.NewLine(ColorPlayhead)
		r.curve[i].StrokeWidth = 2
	}
}

// px e py convertono i valori in coordinate del widget.
func (r *curveRenderer) px(x float64, w float32) float32 {
	p := r.p
	t := (x - p.xMin) / (p.xMax - p.xMin)
	if p.logX {
		t = math.Log(x/p.xMin) / math.Log(p.xMax/p.xMin)
	}
	return float32(t) * w
}

func (r *curveRenderer) py(y float64, h float32) float32 {
	p := r.p
	y = max(p.yMin, min(p.yMax, y))
	return h - float32((y-p.yMin)/(p.yMax-p.yMin))*h
}

func (r *curveRenderer) xAt(i int) float64 {
	p := r.p
	t := float64(i) / plotSegments
	if p.logX {
		return p.xMin * math.Pow(p.xMax/p.xMin, t)
	}
	return p.xMin + t*(p.xMax-p.xMin)
}

func (r *curveRenderer) Layout(size fyne.Size) {
	p := r.p
	w, h := size.Width, size.Height
	r.bg.Resize(size)
	gi := 0
	for _, x := range p.gridX {
		l := r.grid[gi]
		l.Position1, l.Position2 = fyne.NewPos(r.px(x, w), 0), fyne.NewPos(r.px(x, w), h)
		gi++
	}
	for _, y := range p.gridY {
		l := r.grid[gi]
		l.Position1, l.Position2 = fyne.NewPos(0, r.py(y, h)), fyne.NewPos(w, r.py(y, h))
		gi++
	}
	if p.diagonal {
		r.diag.Position1 = fyne.NewPos(r.px(p.xMin, w), r.py(p.xMin, h))
		r.diag.Position2 = fyne.NewPos(r.px(p.xMax, w), r.py(p.xMax, h))
	}
	if p.marker != nil {
		x := r.px(*p.marker, w)
		r.marker.Position1, r.marker.Position2 = fyne.NewPos(x, 0), fyne.NewPos(x, h)
	}
	for i, l := range p.labelsX {
		t := r.labels[i]
		ts := t.MinSize()
		t.Move(fyne.NewPos(r.px(l.x, w)-ts.Width/2, h-ts.Height))
	}
	if p.fn != nil {
		prev := fyne.NewPos(r.px(r.xAt(0), w), r.py(p.fn(r.xAt(0)), h))
		for i, seg := range r.curve {
			x := r.xAt(i + 1)
			next := fyne.NewPos(r.px(x, w), r.py(p.fn(x), h))
			seg.Position1, seg.Position2 = prev, next
			prev = next
		}
	}
	if p.dot != nil {
		const d = 9
		r.dot.Resize(fyne.NewSize(d, d))
		r.dot.Move(fyne.NewPos(r.px(p.dot[0], w)-d/2, r.py(p.dot[1], h)-d/2))
	}
}

func (r *curveRenderer) MinSize() fyne.Size { return fyne.NewSize(120, r.p.height) }

func (r *curveRenderer) Refresh() {
	grid := theme.Color(theme.ColorNameSeparator)
	r.bg.FillColor = theme.Color(theme.ColorNameInputBackground)
	for _, l := range r.grid {
		l.StrokeColor, l.StrokeWidth = grid, 1
	}
	r.diag.StrokeColor, r.diag.StrokeWidth = theme.Color(theme.ColorNameDisabled), 1
	r.diag.Hidden = !r.p.diagonal
	r.marker.StrokeColor, r.marker.StrokeWidth = withAlpha(ColorFading, 0x90), 1
	r.marker.Hidden = r.p.marker == nil
	for _, t := range r.labels {
		t.Color = theme.Color(theme.ColorNamePlaceHolder)
		t.TextSize = theme.CaptionTextSize()
	}
	for _, s := range r.curve {
		s.Hidden = r.p.fn == nil
	}
	r.dot.Hidden = r.p.dot == nil
	r.Layout(r.p.Size())
	canvas.Refresh(r.p)
}

func (r *curveRenderer) Objects() []fyne.CanvasObject {
	objs := []fyne.CanvasObject{r.bg}
	for _, l := range r.grid {
		objs = append(objs, l)
	}
	objs = append(objs, r.diag, r.marker)
	for _, t := range r.labels {
		objs = append(objs, t)
	}
	for _, s := range r.curve {
		objs = append(objs, s)
	}
	return append(objs, r.dot)
}

func (r *curveRenderer) Destroy() {}
