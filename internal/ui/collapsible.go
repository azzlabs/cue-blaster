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
	c.header = newSectionToggle(title, c.toggle)
	c.obj = container.NewVBox(c.header, c.body)
	m.sections = append(m.sections, c)
	c.apply()
	return c
}

func (c *collapsible) setTitle(t string) { c.header.label.SetText(t) }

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

func newSectionToggle(title string, onTap func()) *sectionToggle {
	t := &sectionToggle{onTap: onTap}
	t.label = widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	t.label.SizeName = sizeNameSection
	t.chevron = widget.NewIcon(theme.MenuDropDownIcon())
	top := canvas.NewRectangle(color.Transparent)
	top.SetMinSize(fyne.NewSize(0, 8))
	t.obj = container.NewVBox(top, container.NewBorder(nil, nil, t.chevron, nil, t.label), widget.NewSeparator())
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
