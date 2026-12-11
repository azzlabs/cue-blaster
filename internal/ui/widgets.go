package ui

import (
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

const (
	masterMinDB = -60.0 // in fondo al fader = −∞
	masterMaxDB = 6.0
)

func sectionTitle(text string) fyne.CanvasObject {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

func placeholder(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	l.Alignment = fyne.TextAlignCenter
	l.Wrapping = fyne.TextWrapWord
	return container.NewCenter(l)
}

func colHeader(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func formatDB(db float64) string {
	if db <= masterMinDB {
		return i18n.T("level.minus_inf")
	}
	return i18n.T("level.db", db)
}

// transportButton è un pulsante grande del trasporto (GO, stop): fondo
// traslucido, bordo e contenuto nel colore dell'azione, così sta bene sia sul
// tema scuro sia su quello chiaro. Ha un testo (GO) o un'icona (stop).
type transportButton struct {
	widget.BaseWidget
	tone    color.NRGBA
	text    string
	icon    string // SVG con "{{c}}" al posto del colore
	size    fyne.Size
	hovered bool
	pressed bool
	onTap   func()
}

func newTransportButton(text, icon string, tone color.NRGBA, size fyne.Size, onTap func()) *transportButton {
	b := &transportButton{text: text, icon: icon, tone: tone, size: size, onTap: onTap}
	b.ExtendBaseWidget(b)
	return b
}

func (b *transportButton) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}
func (b *transportButton) MouseIn(*desktop.MouseEvent)    { b.hovered = true; b.Refresh() }
func (b *transportButton) MouseMoved(*desktop.MouseEvent) {}
func (b *transportButton) MouseOut()                      { b.hovered, b.pressed = false, false; b.Refresh() }
func (b *transportButton) MouseDown(*desktop.MouseEvent)  { b.pressed = true; b.Refresh() }
func (b *transportButton) MouseUp(*desktop.MouseEvent)    { b.pressed = false; b.Refresh() }
func (b *transportButton) Cursor() desktop.Cursor         { return desktop.PointerCursor }
func (b *transportButton) MinSize() fyne.Size             { return b.size }

func (b *transportButton) CreateRenderer() fyne.WidgetRenderer {
	r := &transportRenderer{b: b}
	r.bg = canvas.NewRectangle(color.Transparent)
	r.bg.CornerRadius = 8
	r.bg.StrokeWidth = 1.5
	r.label = canvas.NewText(b.text, b.tone)
	r.label.TextSize = 26
	r.label.TextStyle = fyne.TextStyle{Bold: true}
	r.label.Alignment = fyne.TextAlignCenter
	if b.icon != "" {
		r.icon = canvas.NewImageFromResource(nil)
		r.icon.FillMode = canvas.ImageFillContain
	}
	r.Refresh()
	return r
}

type transportRenderer struct {
	b     *transportButton
	bg    *canvas.Rectangle
	label *canvas.Text
	icon  *canvas.Image
}

func (r *transportRenderer) Objects() []fyne.CanvasObject {
	if r.icon != nil {
		return []fyne.CanvasObject{r.bg, r.icon}
	}
	return []fyne.CanvasObject{r.bg, r.label}
}
func (r *transportRenderer) MinSize() fyne.Size { return r.b.size }
func (r *transportRenderer) Destroy()           {}

func (r *transportRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	th := r.label.MinSize().Height
	r.label.Resize(fyne.NewSize(size.Width, th))
	r.label.Move(fyne.NewPos(0, (size.Height-th)/2))
	if r.icon != nil {
		s := min(size.Width, size.Height) * 0.5
		r.icon.Resize(fyne.NewSize(s, s))
		r.icon.Move(fyne.NewPos((size.Width-s)/2, (size.Height-s)/2))
	}
}

func (r *transportRenderer) Refresh() {
	b := r.b
	alpha := uint8(0x30)
	switch {
	case b.pressed:
		alpha = 0x70
	case b.hovered:
		alpha = 0x48
	}
	r.bg.FillColor = withAlpha(b.tone, alpha)
	r.bg.StrokeColor = withAlpha(b.tone, 0xc0)
	r.label.Color = b.tone
	if r.icon != nil {
		r.icon.Resource = tintedResource(b.icon, b.tone)
		r.icon.Refresh()
	}
	r.Layout(b.Size())
	r.bg.Refresh()
	r.label.Refresh()
}

// tintedResource restituisce l'icona SVG con "{{c}}" sostituito dal colore.
func tintedResource(svg string, c color.NRGBA) fyne.Resource {
	hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	return fyne.NewStaticResource("icon"+hex+".svg", []byte(strings.ReplaceAll(svg, "{{c}}", hex)))
}

// Icone dei pulsanti del trasporto.
const (
	svgStop = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="5" y="5" width="14" height="14" rx="2" fill="{{c}}"/></svg>`
	svgCut  = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M5 5L19 19M19 5L5 19" stroke="{{c}}" stroke-width="3" stroke-linecap="round"/></svg>`
)

// fixedWidth avvolge un oggetto dandogli una larghezza fissa.
func fixedWidth(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, o.MinSize().Height)), o)
}

// sectionHeader è il titolo di una sezione dell'inspector: testo più grande,
// con spazio sopra e una riga sotto. La dimensione la dà roomyTheme.
type sectionHeader struct {
	*widget.Label
	obj fyne.CanvasObject
}

const sizeNameSection fyne.ThemeSizeName = "cueblaster.section"

func newSectionHeader(text string) *sectionHeader {
	l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	l.SizeName = sizeNameSection
	top := canvas.NewRectangle(color.Transparent)
	top.SetMinSize(fyne.NewSize(0, 8))
	return &sectionHeader{Label: l, obj: container.NewVBox(top, l, widget.NewSeparator())}
}

// inspectorSection: titolo e contenuto di una sezione dell'inspector.
func inspectorSection(title string, objs ...fyne.CanvasObject) *fyne.Container {
	return container.NewVBox(append([]fyne.CanvasObject{newSectionHeader(title).obj}, objs...)...)
}

// insetLayout dà al contenuto dei margini fissi (l'inspector lascia spazio a
// destra per la barra di scorrimento, che altrimenti copre i controlli).
type insetLayout struct{ left, top, right, bottom float32 }

func (l insetLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(l.left, l.top))
		o.Resize(fyne.NewSize(max(size.Width-l.left-l.right, 0), max(size.Height-l.top-l.bottom, 0)))
	}
}

func (l insetLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	s := fyne.NewSize(0, 0)
	for _, o := range objs {
		s = s.Max(o.MinSize())
	}
	return s.Add(fyne.NewSize(l.left+l.right, l.top+l.bottom))
}

// roomyTheme è il tema dell'app con più spazio tra gli elementi (inspector).
// Delega al tema corrente, così segue il cambio chiaro/scuro.
type roomyTheme struct{}

func (roomyTheme) base() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (t roomyTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return t.base().Color(n, v)
}
func (t roomyTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.base().Font(s) }
func (t roomyTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.base().Icon(n) }
func (t roomyTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case sizeNameSection:
		return t.base().Size(theme.SizeNameText) + 3
	case theme.SizeNamePadding:
		return t.base().Size(n) * 1.5
	}
	return t.base().Size(n)
}
