package ui

import (
	"fmt"
	"hash/crc32"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

const (
	masterMinDB = -60.0 // at the bottom of the fader = −∞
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

// transportButton is a large transport button (GO, stop): translucent
// background, border and content in the action's color, so it looks good on both
// the dark and the light theme. It has a text (GO) or an icon (stop).
type transportButton struct {
	widget.BaseWidget
	tone    color.NRGBA
	text    string
	icon    string // SVG with "{{c}}" in place of the color
	size    fyne.Size
	hovered bool
	pressed bool
	onTap   func()
	tips    *tooltips     // tooltip (above the button)
	tip     func() string // tooltip text, read on hover (shortcuts change)
}

// withTip adds the tooltip to the button.
func (b *transportButton) withTip(tips *tooltips, tip func() string) *transportButton {
	b.tips, b.tip = tips, tip
	return b
}

func newTransportButton(text, icon string, tone color.NRGBA, size fyne.Size, onTap func()) *transportButton {
	b := &transportButton{text: text, icon: icon, tone: tone, size: size, onTap: onTap}
	b.ExtendBaseWidget(b)
	return b
}

func (b *transportButton) Tapped(*fyne.PointEvent) {
	if b.tips != nil {
		b.tips.hide(b)
	}
	if b.onTap != nil {
		b.onTap()
	}
}

func (b *transportButton) MouseIn(*desktop.MouseEvent) {
	b.hovered = true
	b.Refresh()
	if b.tips != nil {
		b.tips.show(b, b.tip(), tipAbove)
	}
}

func (b *transportButton) MouseMoved(*desktop.MouseEvent) {}

func (b *transportButton) MouseOut() {
	b.hovered, b.pressed = false, false
	b.Refresh()
	if b.tips != nil {
		b.tips.hide(b)
	}
}
func (b *transportButton) MouseDown(*desktop.MouseEvent) { b.pressed = true; b.Refresh() }
func (b *transportButton) MouseUp(*desktop.MouseEvent)   { b.pressed = false; b.Refresh() }
func (b *transportButton) Cursor() desktop.Cursor        { return desktop.PointerCursor }
func (b *transportButton) MinSize() fyne.Size            { return b.size }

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

// tintedResource returns the SVG icon with "{{c}}" replaced by the color.
// Fyne caches images by name: the name depends on the content,
// otherwise two icons of the same color would look the same.
func tintedResource(svg string, c color.NRGBA) fyne.Resource {
	hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	data := []byte(strings.ReplaceAll(svg, "{{c}}", hex))
	return fyne.NewStaticResource(fmt.Sprintf("icon-%08x.svg", crc32.ChecksumIEEE(data)), data)
}

// Transport button icons.
const (
	svgStop = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="5" y="5" width="14" height="14" rx="2" fill="{{c}}"/></svg>`
	svgCut  = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M5 5L19 19M19 5L5 19" stroke="{{c}}" stroke-width="3" stroke-linecap="round"/></svg>`
	// Box with a note and a stop badge: stop audio cues.
	svgStopAudio = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="m6.585 5.491c-1.628 0 -2.965 1.337 -2.965 2.965v7.116c0 1.628 1.337 2.967 2.965 2.967h8.138c-0.005 -0.088 -0.007 -0.177 -0.007 -0.266 0 -0.517 0.08 -1.017 0.228 -1.487H6.585c-0.688 0 -1.212 -0.526 -1.212 -1.214v-7.116c0 -0.688 0.524 -1.214 1.212 -1.214h10.775c0.688 0 1.214 0.526 1.214 1.214v4.981c0.354 -0.081 0.723 -0.123 1.101 -0.123 0.22 0 0.438 0.014 0.65 0.042v-4.899c0 -1.628 -1.337 -2.965 -2.965 -2.965zm5.389 3.309v3.795c-0.212 -0.122 -0.458 -0.197 -0.721 -0.197 -0.795 0 -1.438 0.643 -1.438 1.438 0 0.795 0.643 1.44 1.438 1.44 0.795 0 1.44 -0.645 1.44 -1.44v-3.597h1.438v-1.438zm7.702 5.528a3.945 3.945 0 0 0 -3.945 3.945 3.945 3.945 0 0 0 3.945 3.945 3.945 3.945 0 0 0 3.945 -3.945 3.945 3.945 0 0 0 -3.945 -3.945zm-1.262 2.682h2.525v2.525H18.412Z" fill="{{c}}"/></svg>`
	// Screen with a video camera and a stop badge: stop cues with images and videos.
	svgStopVisual = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="m6.592 5.491c-1.628 0 -2.965 1.338 -2.965 2.966v7.116c0 1.628 1.337 2.966 2.965 2.966H10.779v1.998h-1.234c-0.464 0 -0.841 0.377 -0.841 0.841 0 0.464 0.377 0.841 0.841 0.841h4.15c0.464 0 0.841 -0.377 0.841 -0.841 0 -0.464 -0.377 -0.841 -0.841 -0.841h-1.234v-1.998h2.269c-0.005 -0.088 -0.007 -0.177 -0.007 -0.266 0 -0.517 0.08 -1.017 0.228 -1.486h-8.358c-0.688 0 -1.213 -0.526 -1.213 -1.213v-7.116c0 -0.688 0.526 -1.214 1.213 -1.214h10.774c0.688 0 1.215 0.527 1.215 1.214v4.98c0.354 -0.081 0.723 -0.123 1.101 -0.123 0.22 0 0.437 0.016 0.65 0.043v-4.899c0 -1.628 -1.338 -2.966 -2.966 -2.966zm2.64 4.295c-0.212 0 -0.385 0.174 -0.385 0.386v3.854c0 0.212 0.173 0.386 0.385 0.386h4.626c0.212 0 0.385 -0.174 0.385 -0.386v-1.349l1.542 1.542v-4.24l-1.542 1.542v-1.349c0 -0.212 -0.173 -0.386 -0.385 -0.386zm10.45 4.542a3.945 3.945 0 0 0 -3.945 3.945 3.945 3.945 0 0 0 3.945 3.945 3.945 3.945 0 0 0 3.945 -3.945 3.945 3.945 0 0 0 -3.945 -3.945zm-1.262 2.683h2.525v2.525h-2.525z" fill="{{c}}"/></svg>`
)

// fixedWidth wraps an object giving it a fixed width.
func fixedWidth(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, o.MinSize().Height)), o)
}

// sectionHeader is the title of an inspector section: larger text,
// with space above and a line below. appTheme provides the size.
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

// insetLayout gives the content fixed margins (the inspector leaves room on
// the right for the scroll bar, which would otherwise cover the controls).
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

// roomyTheme is the app theme with more space between elements (inspector).
// It delegates to the current theme, so it follows the light/dark switch.
type roomyTheme struct{}

func (roomyTheme) base() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (t roomyTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return t.base().Color(n, v)
}
func (t roomyTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.base().Font(s) }
func (t roomyTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.base().Icon(n) }
func (t roomyTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNamePadding {
		return t.base().Size(n) * 1.5
	}
	return t.base().Size(n) // sizeNameSection included: appTheme provides it
}

// wheelSlider is a slider that can also be adjusted with the wheel (or the
// trackpad) while hovering over it: wheel per notch, on the wheel grid.
// As for wheelEntry, only these sliders intercept the wheel: elsewhere the
// container keeps scrolling.
type wheelSlider struct {
	widget.Slider
	wheel float64
	acc   float32
}

func newWheelSlider(lo, hi, step, wheel float64) *wheelSlider {
	s := &wheelSlider{wheel: wheel}
	s.Min, s.Max, s.Step, s.Orientation = lo, hi, step, widget.Horizontal
	s.ExtendBaseWidget(s)
	return s
}

// Scrolled implements fyne.Scrollable.
func (s *wheelSlider) Scrolled(ev *fyne.ScrollEvent) {
	if s.Disabled() {
		s.acc = 0
		return
	}
	d := ev.Scrolled.DY
	if d == 0 {
		d = ev.Scrolled.DX // Shift + wheel scrolls horizontally
	}
	s.acc += d
	n := int(s.acc / wheelNotch)
	if n == 0 {
		return
	}
	s.acc -= float32(n) * wheelNotch
	s.SetValue(wheelStep(s.Value, n, s.wheel, s.Min, s.Max))
}

// wheelStep moves v by n notches of step, snapping it to the step grid
// without going back (from −12.5 one step of 1 up goes to −12, not to −11.5
// rounded to −12 and then stuck).
func wheelStep(v float64, n int, step, lo, hi float64) float64 {
	const eps = 1e-9
	if n > 0 {
		v = (math.Floor(v/step+eps) + float64(n)) * step
	} else {
		v = (math.Ceil(v/step-eps) + float64(n)) * step
	}
	return min(max(v, lo), hi)
}

// trimVLayout removes part of the top and bottom margin from the content: it
// stretches it by trimV() per side beyond its own area, so the text
// of the labels (which have a large inner padding) stays centered in a
// shorter row. Only for non-interactive content, like the status bar.
type trimVLayout struct{}

func (trimVLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	t := trimV()
	for _, o := range objs {
		o.Move(fyne.NewPos(0, -t))
		o.Resize(fyne.NewSize(size.Width, size.Height+2*t))
	}
}

func (trimVLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	s := fyne.NewSize(0, 0)
	for _, o := range objs {
		s = s.Max(o.MinSize())
	}
	return fyne.NewSize(s.Width, max(s.Height-2*trimV(), 0))
}

// trimV is how much trimVLayout removes per side: two thirds of the labels'
// inner padding.
func trimV() float32 { return theme.InnerPadding() * 2 / 3 }
