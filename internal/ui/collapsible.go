package ui

import (
	"encoding/json"
	"image/color"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Sezioni dell'inspector che si chiudono con un click sul titolo (vedi
// specs/05-interfaccia.md#inspector). Lo stato è per sezione, uguale per
// tutte le cue, e resta nelle preferenze.

const prefCollapsedSections = "ui.inspector.collapsed_sections" // JSON: id delle sezioni chiuse

// collapsible è una sezione con titolo cliccabile e contenuto.
type collapsible struct {
	m      *MainWindow
	id     string
	header *sectionToggle
	body   *fyne.Container
	obj    *fyne.Container
}

// collapsibleSection crea una sezione dell'inspector che si può chiudere.
func collapsibleSection(m *MainWindow, id, title string, objs ...fyne.CanvasObject) *collapsible {
	c := &collapsible{m: m, id: id, body: container.NewVBox(objs...)}
	c.header = newSectionToggle(title, sectionIcon(id), c.toggle)
	c.obj = container.NewVBox(c.header, c.body)
	m.sections = append(m.sections, c)
	c.apply()
	return c
}

func (c *collapsible) setTitle(t string) { c.header.label.SetText(t) }

func (c *collapsible) title() string { return c.header.label.Text }

// shown dice se la sezione compare nell'inspector per la selezione attuale.
func (c *collapsible) shown() bool {
	return c.obj.Visible() && c.m.inspector != nil && c.m.inspector.body.Visible()
}

// openOnlySection apre l'inspector con la sola sezione id aperta: le altre si
// chiudono (striscia dell'inspector chiuso).
func (m *MainWindow) openOnlySection(id string) {
	var set []string
	for _, c := range m.sections {
		if c.id != id && !slices.Contains(set, c.id) {
			set = append(set, c.id)
		}
	}
	data, _ := json.Marshal(set)
	m.app.Preferences().SetString(prefCollapsedSections, string(data))
	for _, c := range m.sections {
		c.apply()
	}
	if m.app.Preferences().Bool(prefInspectorClosed) {
		m.toggleInspector()
	}
	m.inspector.scroll.ScrollToTop()
}

// sectionIcon è l'icona di una sezione (titolo e striscia dell'inspector
// chiuso).
func sectionIcon(id string) fyne.Resource {
	switch id {
	case "midi_out":
		return midiIcon
	case "playback":
		return theme.MediaPlayIcon()
	case "visual":
		return theme.MediaPhotoIcon()
	case "loudness":
		return loudnessIcon
	case "eq":
		return eqIcon
	case "compressor":
		return compressorIcon
	case "trim":
		return theme.ContentCutIcon()
	case "external":
		return triggerIcon
	case "color_notes":
		return theme.ColorPaletteIcon()
	}
	return theme.InfoIcon()
}

// Icone delle sezioni (solo riempimenti: il tema ricolora il fill, non lo
// stroke).
var (
	loudnessIcon = theme.NewThemedResource(fyne.NewStaticResource("loudness.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
			`<rect fill="#000" x="3" y="14" width="3" height="7" rx="1"/><rect fill="#000" x="8" y="10" width="3" height="11" rx="1"/>`+
			`<rect fill="#000" x="13" y="6" width="3" height="15" rx="1"/><rect fill="#000" x="18" y="3" width="3" height="18" rx="1"/></svg>`)))
	eqIcon = theme.NewThemedResource(fyne.NewStaticResource("eq.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
			`<rect fill="#000" x="5" y="3" width="2" height="18"/><rect fill="#000" x="11" y="3" width="2" height="18"/>`+
			`<rect fill="#000" x="17" y="3" width="2" height="18"/><rect fill="#000" x="2.5" y="13" width="7" height="3.5" rx="1"/>`+
			`<rect fill="#000" x="8.5" y="6" width="7" height="3.5" rx="1"/><rect fill="#000" x="14.5" y="15" width="7" height="3.5" rx="1"/></svg>`)))
	compressorIcon = theme.NewThemedResource(fyne.NewStaticResource("compressor.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
			`<path fill="#000" d="M11 2h2v4h3.5L12 10.5 7.5 6H11z"/><path fill="#000" d="M11 22h2v-4h3.5L12 13.5 7.5 18H11z"/>`+
			`<rect fill="#000" x="3" y="11" width="18" height="2"/></svg>`)))
	triggerIcon = theme.NewThemedResource(fyne.NewStaticResource("trigger.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
			`<path fill="#000" d="M13.5 2 4.5 13.5h6l-1.5 8.5 9-11.5h-6z"/></svg>`)))
)

func (c *collapsible) toggle() {
	set := slices.DeleteFunc(c.m.collapsedSections(), func(id string) bool { return id == c.id })
	if !c.closed() {
		set = append(set, c.id)
	}
	data, _ := json.Marshal(set)
	c.m.app.Preferences().SetString(prefCollapsedSections, string(data))
	c.apply()
}

func (c *collapsible) closed() bool { return slices.Contains(c.m.collapsedSections(), c.id) }

func (c *collapsible) apply() {
	closed := c.closed()
	showIf(c.body, !closed)
	c.header.setOpen(!closed)
}

func (m *MainWindow) collapsedSections() []string {
	var out []string
	_ = json.Unmarshal([]byte(m.app.Preferences().String(prefCollapsedSections)), &out)
	return out
}

// sectionToggle è il titolo cliccabile: freccia, testo grande e una riga
// sotto (come sectionHeader).
type sectionToggle struct {
	widget.BaseWidget
	label   *widget.Label
	chevron *widget.Icon
	onTap   func()
	obj     fyne.CanvasObject
}

func newSectionToggle(title string, icon fyne.Resource, onTap func()) *sectionToggle {
	t := &sectionToggle{onTap: onTap}
	t.label = widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	t.label.SizeName = sizeNameSection
	t.chevron = widget.NewIcon(theme.MenuDropDownIcon())
	top := canvas.NewRectangle(color.Transparent)
	top.SetMinSize(fyne.NewSize(0, 8))
	lead := container.NewHBox(t.chevron, widget.NewIcon(icon))
	t.obj = container.NewVBox(top, container.NewBorder(nil, nil, lead, nil, t.label), widget.NewSeparator())
	t.ExtendBaseWidget(t)
	return t
}

func (t *sectionToggle) setOpen(open bool) {
	if open {
		t.chevron.SetResource(theme.MenuDropDownIcon())
	} else {
		t.chevron.SetResource(menuRightIcon)
	}
}

func (t *sectionToggle) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(t.obj) }
func (t *sectionToggle) Tapped(*fyne.PointEvent)             { t.onTap() }
func (t *sectionToggle) Cursor() desktop.Cursor              { return desktop.PointerCursor }

// menuRightIcon è il triangolino "▸" delle sezioni chiuse (gemello di
// theme.MenuDropDownIcon, che è "▾").
var menuRightIcon = theme.NewThemedResource(fyne.NewStaticResource("menu-right.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="#000" d="M10 17l5-5-5-5v10z"/></svg>`)))
