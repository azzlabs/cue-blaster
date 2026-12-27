package ui

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// verticalLabel è un testo girato di 90° (si legge dal basso verso l'alto),
// per le strisce dei pannelli chiusi. Fyne non ruota il testo: lo si disegna
// in un'immagine con il font del tema e la si ruota. Si ridisegna quando
// cambiano tema, colore o scala.
type verticalLabel struct {
	widget.BaseWidget
	text string
}

func newVerticalLabel(text string) *verticalLabel {
	l := &verticalLabel{text: text}
	l.ExtendBaseWidget(l)
	return l
}

// vlabelOversample: l'immagine si disegna a questa densità rispetto alla
// scala della finestra, così resta nitida anche sugli schermi ad alta densità.
const vlabelOversample = 2

func (l *verticalLabel) CreateRenderer() fyne.WidgetRenderer {
	img := canvas.NewImageFromImage(nil)
	img.FillMode = canvas.ImageFillStretch
	img.ScaleMode = canvas.ImageScaleSmooth
	r := &vlabelRenderer{l: l, img: img}
	r.Refresh()
	return r
}

type vlabelRenderer struct {
	l       *verticalLabel
	img     *canvas.Image
	key     string    // testo, colore e dimensione dell'immagine attuale
	minSize fyne.Size // in unità di Fyne
}

func (r *vlabelRenderer) Layout(size fyne.Size) {
	// Centrata in orizzontale, in fondo allo spazio.
	r.img.Resize(r.minSize)
	r.img.Move(fyne.NewPos((size.Width-r.minSize.Width)/2, size.Height-r.minSize.Height))
}

func (r *vlabelRenderer) MinSize() fyne.Size           { return r.minSize }
func (r *vlabelRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.img} }
func (r *vlabelRenderer) Destroy()                     {}

func (r *vlabelRenderer) Refresh() {
	th := r.l.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	col := th.Color(theme.ColorNamePlaceHolder, v)
	size := th.Size(theme.SizeNameText)
	scale := float32(1)
	if c := fyne.CurrentApp().Driver().CanvasForObject(r.l); c != nil {
		scale = c.Scale()
	}
	px := float64(size * scale * vlabelOversample)
	cr, cg, cb, ca := col.RGBA()
	key := fmt.Sprintf("%s|%d,%d,%d,%d|%.1f", r.l.text, cr, cg, cb, ca, px)
	if key != r.key {
		r.key = key
		if img := renderVertical(r.l.text, px, col); img != nil {
			r.img.Image = img
			b := img.Bounds()
			d := scale * vlabelOversample
			r.minSize = fyne.NewSize(float32(b.Dx())/d, float32(b.Dy())/d)
		}
	}
	r.Layout(r.l.Size())
	r.img.Refresh()
}

var (
	vlabelFontOnce sync.Once
	vlabelFont     *opentype.Font
)

// renderVertical disegna text alla dimensione px (pixel) e lo ruota di 90°
// in senso antiorario.
func renderVertical(text string, px float64, col color.Color) image.Image {
	vlabelFontOnce.Do(func() {
		if f, err := opentype.Parse(theme.TextBoldFont().Content()); err == nil {
			vlabelFont = f
		} else if f, err := opentype.Parse(theme.TextFont().Content()); err == nil {
			vlabelFont = f
		}
	})
	if vlabelFont == nil || text == "" || px <= 0 {
		return nil
	}
	face, err := opentype.NewFace(vlabelFont, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	defer face.Close()
	m := face.Metrics()
	w := font.MeasureString(face, text).Ceil()
	h := (m.Ascent + m.Descent).Ceil()
	if w <= 0 || h <= 0 {
		return nil
	}
	flat := image.NewNRGBA(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: flat, Src: image.NewUniform(col), Face: face, Dot: fixed.P(0, m.Ascent.Ceil())}
	d.DrawString(text)
	// Rotazione antioraria: (x, y) → (y, w-1-x).
	out := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			out.SetNRGBA(y, w-1-x, flat.NRGBAAt(x, y))
		}
	}
	return out
}
