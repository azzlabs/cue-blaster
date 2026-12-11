package ui

import (
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// collectionsPanel è la barra laterale delle collezioni.
type collectionsPanel struct {
	m       *MainWindow
	list    *widget.List
	root    fyne.CanvasObject
	syncing bool
}

func newCollectionsPanel(m *MainWindow) *collectionsPanel {
	p := &collectionsPanel{m: m}
	p.list = widget.NewList(
		func() int { return len(m.snap.Show.Collections) },
		func() fyne.CanvasObject { return newCollectionRow(p) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			cols := m.snap.Show.Collections
			if i >= len(cols) {
				return
			}
			r := o.(*collectionRow)
			r.colID = cols[i].ID
			name, badge := r.name, r.badge
			name.SetText(cols[i].Name)
			if cols[i].Background != nil {
				r.bg.Show()
			} else {
				r.bg.Hide()
			}
			n := 0
			for _, q := range cols[i].Cues {
				if m.snap.Active[q.ID] {
					n++
				}
			}
			if n > 0 {
				badge.SetText("● " + strconv.Itoa(n))
			} else {
				badge.SetText("")
			}
		},
	)
	p.list.OnSelected = func(i widget.ListItemID) {
		if p.syncing {
			return
		}
		if cols := m.snap.Show.Collections; i < len(cols) {
			m.selectCollection(cols[i].ID)
		}
		m.win.Canvas().Unfocus() // i tasti tornano alla lista delle cue
	}

	btn := func(icon fyne.Resource, tip string, f func()) *widget.Button {
		b := widget.NewButtonWithIcon("", icon, f)
		b.Importance = widget.LowImportance
		_ = tip
		return b
	}
	buttons := container.NewHBox(
		btn(theme.ContentAddIcon(), "", p.add),
		btn(theme.ContentRemoveIcon(), "", p.remove),
		btn(theme.DocumentCreateIcon(), "", p.rename),
		layout.NewSpacer(),
		btn(theme.MoveUpIcon(), "", func() { p.move(-1) }),
		btn(theme.MoveDownIcon(), "", func() { p.move(+1) }),
	)
	p.root = container.NewBorder(nil, buttons, nil, nil, p.list)
	return p
}

func (p *collectionsPanel) object() fyne.CanvasObject { return p.root }

func (p *collectionsPanel) refresh() {
	p.syncing = true
	defer func() { p.syncing = false }()
	p.list.Refresh()
	if _, i := p.m.snap.Show.Collection(p.m.colID); i >= 0 {
		p.list.Select(i)
	} else {
		p.list.UnselectAll()
	}
}

func (p *collectionsPanel) add() {
	n := len(p.m.snap.Show.Collections) + 1
	if p.m.exec(core.AddCollection{Name: i18n.T("collection.default_name", n)}) {
		s := p.m.core.Snapshot()
		if cols := s.Show.Collections; len(cols) > 0 {
			p.m.colID, p.m.selCueID = cols[len(cols)-1].ID, ""
		}
	}
}

func (p *collectionsPanel) remove() {
	col := p.m.collection()
	if col == nil {
		return
	}
	id := col.ID
	do := func() { p.m.exec(core.RemoveCollection{ID: id}) }
	if len(col.Cues) == 0 {
		do()
		return
	}
	dialog.ShowConfirm(i18n.T("confirm.remove_collection.title"),
		i18n.T("confirm.remove_collection.body", col.Name, len(col.Cues)),
		func(ok bool) {
			if ok {
				do()
			}
		}, p.m.win)
}

func (p *collectionsPanel) rename() {
	col := p.m.collection()
	if col == nil || p.m.snap.SceneMode {
		return
	}
	id := col.ID
	p.m.renameDialog(i18n.T("dialog.rename_collection"), col.Name, func(name string) {
		p.m.exec(core.RenameCollection{ID: id, Name: name})
	})
}

// collectionRow è una riga della barra delle collezioni; il click destro apre
// il menu della collezione (il click normale lo gestisce la lista).
type collectionRow struct {
	widget.BaseWidget
	p           *collectionsPanel
	colID       string
	name, badge *widget.Label
	bg          *widget.Icon // la collezione ha uno sfondo
}

func newCollectionRow(p *collectionsPanel) *collectionRow {
	r := &collectionRow{p: p, name: widget.NewLabel(""), badge: widget.NewLabel(""), bg: widget.NewIcon(theme.MediaPhotoIcon())}
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.badge.Importance = widget.SuccessImportance
	r.ExtendBaseWidget(r)
	return r
}

func (r *collectionRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewBorder(nil, nil, nil, container.NewHBox(r.bg, r.badge), r.name))
}

func (r *collectionRow) TappedSecondary(e *fyne.PointEvent) {
	p, m := r.p, r.p.m
	if r.colID == "" {
		return
	}
	m.selectCollection(r.colID)
	p.refresh()
	m.win.Canvas().Unfocus()
	locked := m.snap.SceneMode
	rename := item(i18n.T("menu.rename"), p.rename)
	colID := r.colID
	background := item(i18n.T("colbg.menu"), func() { m.collectionBackgroundDialog(colID) })
	up := item(i18n.T("collection.move_up"), func() { p.move(-1) })
	down := item(i18n.T("collection.move_down"), func() { p.move(+1) })
	remove := item(i18n.T("collection.remove"), p.remove)
	add := item(i18n.T("menu.edit.new_collection"), p.add)
	for _, it := range []*fyne.MenuItem{rename, background, up, down, remove, add} {
		it.Disabled = locked
	}
	menu := fyne.NewMenu("", rename, background, fyne.NewMenuItemSeparator(), up, down, fyne.NewMenuItemSeparator(),
		add, remove)
	widget.ShowPopUpMenuAtPosition(menu, m.win.Canvas(), e.AbsolutePosition)
}

func (p *collectionsPanel) move(delta int) {
	if p.m.colID != "" {
		p.m.exec(core.MoveCollection{ID: p.m.colID, Delta: delta})
	}
}
