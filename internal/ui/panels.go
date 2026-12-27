package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// The sidebar (Collections / Video outputs) and the inspector collapse: a thin
// strip remains (see specs/05-interface.md#layout). The state stays
// in the preferences. Double click on the divider: collapses or reopens the panel.
//
// In the strips: at the top the button to reopen and the shortcuts (an eye
// for each output window; the inspector section icons), at the
// bottom the panel name written vertically.

const (
	prefSidebarClosed   = "ui.sidebar_closed"
	prefInspectorClosed = "ui.inspector_closed"
)

// panels holds the parts of the window that get recomposed.
type panels struct {
	m          *MainWindow
	area       *fyne.Container // container of the central part of the window
	side       fyne.CanvasObject
	center     fyne.CanvasObject
	inspector  fyne.CanvasObject
	sideRail   fyne.CanvasObject
	inspRail   fyne.CanvasObject
	sideIcons  *fyne.Container // output window eyes
	inspIcons  *fyne.Container // inspector section icons
	inspSig    string          // sections shown in the strip (so it is not redone at every update)
	sideOffset float64
	inspOffset float64
	mainSplit  *panelSplit
	rightSplit *panelSplit
}

// collapseButton is the flat button with the arrow that collapses or reopens a
// panel.
func collapseButton(icon fyne.Resource, run func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, run)
	b.Importance = widget.LowImportance
	return b
}

func (m *MainWindow) buildPanels(side, center, inspector fyne.CanvasObject) fyne.CanvasObject {
	p := &panels{m: m, center: center, sideOffset: 0.17, inspOffset: 0.72}
	// The button to collapse the sidebar sits above the tabs, on the right.
	closeSide := collapseButton(theme.NavigateBackIcon(), m.toggleSidebar)
	p.side = container.NewStack(side, container.NewVBox(container.NewHBox(layout.NewSpacer(), closeSide)))
	p.inspector = inspector
	p.sideIcons, p.inspIcons = container.NewVBox(), container.NewVBox()
	p.sideRail = railContainer(
		newTipButton(m.tips, theme.NavigateNextIcon(), i18n.T("panels.show_sidebar"), tipRight, m.toggleSidebar),
		p.sideIcons, i18n.T("panels.sidebar_label"))
	p.inspRail = railContainer(
		newTipButton(m.tips, theme.NavigateBackIcon(), i18n.T("panels.show_inspector"), tipLeft, m.toggleInspector),
		p.inspIcons, i18n.T("panels.inspector_label"))
	p.area = container.NewStack()
	m.panels = p
	p.layout()
	return p.area
}

// railContainer is the strip of a collapsed panel: button to reopen it,
// shortcuts and, at the bottom, the name written vertically.
func railContainer(open fyne.CanvasObject, icons *fyne.Container, label string) fyne.CanvasObject {
	bottom := canvas.NewRectangle(color.Transparent)
	bottom.SetMinSize(fyne.NewSize(0, theme.Padding()*3))
	top := container.NewVBox(open, widget.NewSeparator(), icons)
	return container.NewBorder(top, container.NewVBox(newVerticalLabel(label), bottom), nil, nil)
}

// layout recomposes the window according to the panel state, keeping
// the divider positions.
func (p *panels) layout() {
	prefs := p.m.app.Preferences()
	if p.mainSplit != nil && p.mainSplit.collapsed == 0 {
		p.sideOffset = p.mainSplit.Offset
	}
	if p.rightSplit != nil && p.rightSplit.collapsed == 0 {
		p.inspOffset = p.rightSplit.Offset
	}
	p.m.tips.hide(nil) // the button under the mouse may disappear

	insp, inspColl := p.inspector, 0
	if prefs.Bool(prefInspectorClosed) {
		insp, inspColl = p.inspRail, 1
		p.inspSig = "" // the strip is redone
		p.refreshInspRail()
	}
	p.rightSplit = newPanelSplit(p.center, insp, p.inspOffset, inspColl, p.m.toggleInspector)

	side, sideColl := p.side, 0
	if prefs.Bool(prefSidebarClosed) {
		side, sideColl = p.sideRail, -1
		p.refreshSideRail()
	}
	p.mainSplit = newPanelSplit(side, p.rightSplit, p.sideOffset, sideColl, p.m.toggleSidebar)
	p.area.Objects = []fyne.CanvasObject{p.mainSplit}
	p.area.Refresh()
}

// refreshSideRail redoes the output window eyes in the strip
// of the collapsed sidebar: they work like "Show" in the Video outputs panel.
func (p *panels) refreshSideRail() {
	o := p.m.outputs
	if o == nil || !p.m.app.Preferences().Bool(prefSidebarClosed) {
		return
	}
	p.sideIcons.RemoveAll()
	for _, d := range p.m.snap.Show.Settings.VideoOutputs {
		w := o.wins[d.ID]
		open := w != nil && w.open
		icon, tip := theme.VisibilityIcon(), i18n.T("panels.output_show", d.Name)
		if open {
			icon, tip = theme.VisibilityOffIcon(), i18n.T("panels.output_hide", d.Name)
		}
		id := d.ID
		p.sideIcons.Add(newTipButton(p.m.tips, icon, tip, tipRight, func() {
			if w := o.wins[id]; w != nil {
				w.toggle()
			}
		}))
	}
	p.sideIcons.Refresh()
}

// refreshInspRail redoes the section icons in the strip of the collapsed
// inspector: only the sections the inspector shows for the current selection.
// A click opens the inspector with only that section expanded.
func (p *panels) refreshInspRail() {
	if !p.m.app.Preferences().Bool(prefInspectorClosed) {
		return
	}
	var shown []*collapsible
	var sig strings.Builder
	// In the order the sections appear in the inspector (m.sections is
	// in the order they were created).
	if p.m.inspector != nil {
		for _, o := range p.m.inspector.body.Objects {
			for _, c := range p.m.sections {
				if c.obj == o && c.shown() {
					shown = append(shown, c)
					sig.WriteString(c.id + "=" + c.title() + ";")
				}
			}
		}
	}
	if sig.String() == p.inspSig {
		return
	}
	p.inspSig = sig.String()
	p.inspIcons.RemoveAll()
	for _, c := range shown {
		id := c.id
		p.inspIcons.Add(newTipButton(p.m.tips, sectionIcon(id), c.title(), tipLeft, func() { p.m.openOnlySection(id) }))
	}
	p.inspIcons.Refresh()
}

// toggleSidebar collapses or reopens the sidebar (Collections and Video outputs).
func (m *MainWindow) toggleSidebar() {
	p := m.app.Preferences()
	p.SetBool(prefSidebarClosed, !p.Bool(prefSidebarClosed))
	m.panels.layout()
	m.refreshMenu()
}

// toggleInspector collapses or reopens the inspector.
func (m *MainWindow) toggleInspector() {
	p := m.app.Preferences()
	p.SetBool(prefInspectorClosed, !p.Bool(prefInspectorClosed))
	m.panels.layout()
	m.refreshMenu()
}

// showSidebarTab opens the sidebar (if collapsed) on tab i.
func (m *MainWindow) showSidebarTab(i int) {
	if m.app.Preferences().Bool(prefSidebarClosed) {
		m.toggleSidebar()
	}
	m.sideTabs.SelectIndex(i)
}

// inspectorHeader is the inspector title with the button to collapse it.
func (m *MainWindow) inspectorHeader() fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil, collapseButton(theme.NavigateNextIcon(), m.toggleInspector),
		sectionTitle(i18n.T("inspector.title")))
}
