package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// navTabs sono le schede della finestra delle impostazioni: un elenco di voci
// a sinistra ([icona] voce, su una riga) e la pagina scelta a destra. Prende
// il posto di container.AppTabs, che con le schede a lato mette l'icona sopra
// il testo e a ogni cambio rinfresca il contenuto di tutte le schede.
type navTabs struct {
	items    []*navItem
	pages    []fyne.CanvasObject
	selected int
	obj      fyne.CanvasObject
}

// navTab è una scheda: voce dell'elenco e pagina.
type navTab struct {
	label string
	icon  fyne.Resource
	page  fyne.CanvasObject
}

func newNavTabs(tabs ...navTab) *navTabs {
	t := &navTabs{selected: -1}
	list := container.NewVBox()
	stack := container.NewStack()
	for i, tab := range tabs {
		it := newNavItem(tab.label, tab.icon, func() { t.SelectIndex(i) })
		t.items = append(t.items, it)
		t.pages = append(t.pages, tab.page)
		list.Add(it)
		stack.Add(tab.page)
		tab.page.Hide()
	}
	side := container.New(insetLayout{left: 6, top: 6, right: 6, bottom: 6}, list)
	t.obj = container.NewBorder(nil, nil, container.NewHBox(side, widget.NewSeparator()), nil, stack)
	t.SelectIndex(0)
	return t
}

// SelectIndex mostra la scheda i.
func (t *navTabs) SelectIndex(i int) {
	if i < 0 || i >= len(t.pages) || i == t.selected {
		return
	}
	if t.selected >= 0 {
		t.pages[t.selected].Hide()
		t.items[t.selected].setSelected(false)
	}
	t.selected = i
	t.pages[i].Show()
	t.items[i].setSelected(true)
}

// navItem è una voce dell'elenco delle schede: icona e testo un po' più
// piccoli del normale, sfondo al passaggio del mouse, colore principale se
// scelta.
type navItem struct {
	widget.BaseWidget
	label    string
	icon     fyne.Resource
	onTap    func()
	selected bool
	hovered  bool
}

func newNavItem(label string, icon fyne.Resource, onTap func()) *navItem {
	n := &navItem{label: label, icon: icon, onTap: onTap}
	n.ExtendBaseWidget(n)
	return n
}

func (n *navItem) setSelected(on bool) {
	if n.selected != on {
		n.selected = on
		n.Refresh()
	}
}

func (n *navItem) Tapped(*fyne.PointEvent) {
	if n.onTap != nil {
		n.onTap()
	}
}
func (n *navItem) MouseIn(*desktop.MouseEvent)    { n.hovered = true; n.Refresh() }
func (n *navItem) MouseMoved(*desktop.MouseEvent) {}
func (n *navItem) MouseOut()                      { n.hovered = false; n.Refresh() }
func (n *navItem) Cursor() desktop.Cursor         { return desktop.PointerCursor }

func (n *navItem) CreateRenderer() fyne.WidgetRenderer {
	r := &navItemRenderer{n: n, bg: canvas.NewRectangle(color.Transparent), text: canvas.NewText(n.label, color.Black),
		icon: canvas.NewImageFromResource(nil)}
	r.icon.FillMode = canvas.ImageFillContain
	r.Refresh()
	return r
}

type navItemRenderer struct {
	n    *navItem
	bg   *canvas.Rectangle
	text *canvas.Text
	icon *canvas.Image
}

// Misure della voce, in proporzione al tema (seguono la scala dell'interfaccia).
func (r *navItemRenderer) metrics() (textSize, iconSize, padX, padY, gap float32) {
	th := r.n.Theme()
	textSize = th.Size(theme.SizeNameText) * 0.93
	iconSize = th.Size(theme.SizeNameInlineIcon) * 0.8
	inner := th.Size(theme.SizeNameInnerPadding) // 6 a scala 1
	return textSize, iconSize, inner * 5 / 3, inner * 7 / 6, inner * 4 / 3
}

func (r *navItemRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.icon, r.text}
}

func (r *navItemRenderer) MinSize() fyne.Size {
	_, iconSize, padX, padY, gap := r.metrics()
	ts := r.text.MinSize()
	return fyne.NewSize(padX*2+iconSize+gap+ts.Width, padY*2+max(iconSize, ts.Height))
}

func (r *navItemRenderer) Layout(size fyne.Size) {
	_, iconSize, padX, _, gap := r.metrics()
	r.bg.Resize(size)
	r.icon.Resize(fyne.NewSquareSize(iconSize))
	r.icon.Move(fyne.NewPos(padX, (size.Height-iconSize)/2))
	ts := r.text.MinSize()
	r.text.Resize(ts)
	r.text.Move(fyne.NewPos(padX+iconSize+gap, (size.Height-ts.Height)/2))
}

func (r *navItemRenderer) Refresh() {
	n := r.n
	th := n.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	textSize, _, _, _, _ := r.metrics()
	r.text.Text = n.label
	r.text.TextSize = textSize
	r.text.TextStyle = fyne.TextStyle{Bold: n.selected}
	r.bg.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	switch {
	case n.selected:
		r.text.Color = th.Color(theme.ColorNamePrimary, v)
		r.icon.Resource = theme.NewPrimaryThemedResource(n.icon)
		r.bg.FillColor = withAlpha(toNRGBA(th.Color(theme.ColorNamePrimary, v)), 0x26)
	case n.hovered:
		r.text.Color = th.Color(theme.ColorNameForeground, v)
		r.icon.Resource = n.icon
		r.bg.FillColor = th.Color(theme.ColorNameHover, v)
	default:
		r.text.Color = th.Color(theme.ColorNameForeground, v)
		r.icon.Resource = n.icon
		r.bg.FillColor = color.Transparent
	}
	r.Layout(n.Size())
	r.bg.Refresh()
	r.text.Refresh()
	r.icon.Refresh()
}

func (r *navItemRenderer) Destroy() {}

func toNRGBA(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

// networkIcon è l'icona della scheda Rete: un globo. Solo riempimenti: Fyne
// ricolora col tema il fill, non lo stroke (un contorno resterebbe nero).
var networkIcon = theme.NewThemedResource(fyne.NewStaticResource("network.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
		`<path fill="#000" fill-rule="evenodd" d="M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18zm0 1.8a7.2 7.2 0 1 0 0 14.4 7.2 7.2 0 0 0 0-14.4z"/>`+
		`<path fill="#000" fill-rule="evenodd" d="M12 3a4 9 0 1 1 0 18 4 9 0 0 1 0-18zm0 1.8a2.2 7.2 0 1 0 0 14.4 2.2 7.2 0 0 0 0-14.4z"/>`+
		`<rect fill="#000" x="3" y="11.1" width="18" height="1.8"/>`+
		`<rect fill="#000" x="4.5" y="6.6" width="15" height="1.8"/>`+
		`<rect fill="#000" x="4.5" y="15.6" width="15" height="1.8"/></svg>`)))
