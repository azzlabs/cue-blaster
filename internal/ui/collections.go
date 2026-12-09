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
		func() fyne.CanvasObject {
			name := widget.NewLabel("")
			name.Truncation = fyne.TextTruncateEllipsis
			badge := widget.NewLabel("")
			badge.Importance = widget.SuccessImportance
			return container.NewBorder(nil, nil, nil, badge, name)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			cols := m.snap.Show.Collections
			if i >= len(cols) {
				return
			}
			c := o.(*fyne.Container)
			name, badge := c.Objects[0].(*widget.Label), c.Objects[1].(*widget.Label)
			name.SetText(cols[i].Name)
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
	p.root = container.NewBorder(sectionTitle(i18n.T("sidebar.collections")), buttons, nil, nil, p.list)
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
	if col == nil {
		return
	}
	id := col.ID
	entry := widget.NewEntry()
	entry.SetText(col.Name)
	form := dialog.NewForm(i18n.T("dialog.rename_collection"), i18n.T("dialog.ok"), i18n.T("dialog.cancel"),
		[]*widget.FormItem{widget.NewFormItem(i18n.T("dialog.name"), entry)},
		func(ok bool) {
			if ok && entry.Text != "" {
				p.m.exec(core.RenameCollection{ID: id, Name: entry.Text})
			}
		}, p.m.win)
	form.Resize(fyne.NewSize(360, 160))
	form.Show()
	p.m.win.Canvas().Focus(entry)
}

func (p *collectionsPanel) move(delta int) {
	if p.m.colID != "" {
		p.m.exec(core.MoveCollection{ID: p.m.colID, Delta: delta})
	}
}
