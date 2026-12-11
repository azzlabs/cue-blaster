package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Barra laterale (Collezioni / Uscite video) e inspector si chiudono: resta
// una striscia sottile con il pulsante per riaprirli (vedi
// specs/05-interfaccia.md#layout). Lo stato resta nelle preferenze.

const (
	prefSidebarClosed   = "ui.sidebar_closed"
	prefInspectorClosed = "ui.inspector_closed"
)

// panels tiene le parti della finestra che si ricompongono.
type panels struct {
	m          *MainWindow
	area       *fyne.Container // contenitore della parte centrale della finestra
	side       fyne.CanvasObject
	center     fyne.CanvasObject
	inspector  fyne.CanvasObject
	sideRail   fyne.CanvasObject
	inspRail   fyne.CanvasObject
	sideOffset float64
	inspOffset float64
	mainSplit  *container.Split
	rightSplit *container.Split
}

// collapseButton è il pulsante piatto con la freccia che chiude o riapre un
// pannello.
func collapseButton(icon fyne.Resource, run func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, run)
	b.Importance = widget.LowImportance
	return b
}

func (m *MainWindow) buildPanels(side, center, inspector fyne.CanvasObject) fyne.CanvasObject {
	p := &panels{m: m, center: center, sideOffset: 0.17, inspOffset: 0.72}
	// Il pulsante per chiudere la barra laterale sta sopra le schede, a destra.
	closeSide := collapseButton(theme.NavigateBackIcon(), m.toggleSidebar)
	p.side = container.NewStack(side, container.NewVBox(container.NewHBox(layout.NewSpacer(), closeSide)))
	p.inspector = inspector
	p.sideRail = container.NewVBox(collapseButton(theme.NavigateNextIcon(), m.toggleSidebar))
	p.inspRail = container.NewVBox(collapseButton(theme.NavigateBackIcon(), m.toggleInspector))
	p.area = container.NewStack()
	m.panels = p
	p.layout()
	return p.area
}

// layout ricompone la finestra secondo lo stato dei pannelli, conservando
// la posizione dei divisori.
func (p *panels) layout() {
	prefs := p.m.app.Preferences()
	if p.mainSplit != nil {
		p.sideOffset = p.mainSplit.Offset
	}
	if p.rightSplit != nil {
		p.inspOffset = p.rightSplit.Offset
	}
	p.mainSplit, p.rightSplit = nil, nil

	var right fyne.CanvasObject
	if prefs.Bool(prefInspectorClosed) {
		right = container.NewBorder(nil, nil, nil, container.NewHBox(widget.NewSeparator(), p.inspRail), p.center)
	} else {
		p.rightSplit = container.NewHSplit(p.center, p.inspector)
		p.rightSplit.Offset = p.inspOffset
		right = p.rightSplit
	}
	var all fyne.CanvasObject
	if prefs.Bool(prefSidebarClosed) {
		all = container.NewBorder(nil, nil, container.NewHBox(p.sideRail, widget.NewSeparator()), nil, right)
	} else {
		p.mainSplit = container.NewHSplit(p.side, right)
		p.mainSplit.Offset = p.sideOffset
		all = p.mainSplit
	}
	p.area.Objects = []fyne.CanvasObject{all}
	p.area.Refresh()
}

// toggleSidebar chiude o riapre la barra laterale (Collezioni e Uscite video).
func (m *MainWindow) toggleSidebar() {
	p := m.app.Preferences()
	p.SetBool(prefSidebarClosed, !p.Bool(prefSidebarClosed))
	m.panels.layout()
	m.refreshMenu()
}

// toggleInspector chiude o riapre l'inspector.
func (m *MainWindow) toggleInspector() {
	p := m.app.Preferences()
	p.SetBool(prefInspectorClosed, !p.Bool(prefInspectorClosed))
	m.panels.layout()
	m.refreshMenu()
}

// showSidebarTab apre la barra laterale (se chiusa) sulla scheda i.
func (m *MainWindow) showSidebarTab(i int) {
	if m.app.Preferences().Bool(prefSidebarClosed) {
		m.toggleSidebar()
	}
	m.sideTabs.SelectIndex(i)
}

// inspectorHeader è il titolo dell'inspector con il pulsante per chiuderlo.
func (m *MainWindow) inspectorHeader() fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil, collapseButton(theme.NavigateNextIcon(), m.toggleInspector),
		sectionTitle(i18n.T("inspector.title")))
}
