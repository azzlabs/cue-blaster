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

	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Barra laterale (Collezioni / Uscite video) e inspector si chiudono: resta
// una striscia sottile (vedi specs/05-interfaccia.md#layout). Lo stato resta
// nelle preferenze. Doppio click sul divisore: chiude o riapre il pannello.
//
// Nelle strisce: in alto il pulsante per riaprire e le scorciatoie (un occhio
// per ogni finestra di uscita; le icone delle sezioni dell'inspector), in
// basso il nome del pannello in verticale.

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
	sideIcons  *fyne.Container // occhi delle finestre di uscita
	inspIcons  *fyne.Container // icone delle sezioni dell'inspector
	inspSig    string          // sezioni mostrate nella striscia (per non rifarla a ogni aggiornamento)
	sideOffset float64
	inspOffset float64
	mainSplit  *panelSplit
	rightSplit *panelSplit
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

// railContainer è la striscia di un pannello chiuso: pulsante per riaprirlo,
// scorciatoie e, in basso, il nome in verticale.
func railContainer(open fyne.CanvasObject, icons *fyne.Container, label string) fyne.CanvasObject {
	bottom := canvas.NewRectangle(color.Transparent)
	bottom.SetMinSize(fyne.NewSize(0, theme.Padding()*3))
	top := container.NewVBox(open, widget.NewSeparator(), icons)
	return container.NewBorder(top, container.NewVBox(newVerticalLabel(label), bottom), nil, nil)
}

// layout ricompone la finestra secondo lo stato dei pannelli, conservando
// la posizione dei divisori.
func (p *panels) layout() {
	prefs := p.m.app.Preferences()
	if p.mainSplit != nil && p.mainSplit.collapsed == 0 {
		p.sideOffset = p.mainSplit.Offset
	}
	if p.rightSplit != nil && p.rightSplit.collapsed == 0 {
		p.inspOffset = p.rightSplit.Offset
	}
	p.m.tips.hide(nil) // il pulsante sotto il mouse può sparire

	insp, inspColl := p.inspector, 0
	if prefs.Bool(prefInspectorClosed) {
		insp, inspColl = p.inspRail, 1
		p.inspSig = "" // la striscia si rifà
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

// refreshSideRail rifà gli occhi delle finestre di uscita nella striscia
// della barra laterale chiusa: fanno come "Mostra" nel pannello Uscite video.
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

// refreshInspRail rifà le icone delle sezioni nella striscia dell'inspector
// chiuso: solo le sezioni che l'inspector mostra per la selezione attuale.
// Un click apre l'inspector con quella sola sezione aperta.
func (p *panels) refreshInspRail() {
	if !p.m.app.Preferences().Bool(prefInspectorClosed) {
		return
	}
	var shown []*collapsible
	var sig strings.Builder
	// Nell'ordine in cui le sezioni compaiono nell'inspector (m.sections è
	// nell'ordine in cui sono state create).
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
