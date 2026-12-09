package ui

import (
	"log/slog"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

type menuRefs struct {
	recent    *fyne.Menu
	device    *fyne.Menu
	buffer    *fyne.Menu
	tone      *fyne.MenuItem
	save      *fyne.MenuItem
	remove    *fyne.MenuItem
	moveUp    *fyne.MenuItem
	moveDown  *fyne.MenuItem
	toggle    *fyne.MenuItem
	stopCue   *fyne.MenuItem
	cutCue    *fyne.MenuItem
	renameCol *fyne.MenuItem
}

var refs menuRefs

func shortcut(key fyne.KeyName, mod fyne.KeyModifier) fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: key, Modifier: mod}
}

func item(label string, action func()) *fyne.MenuItem { return fyne.NewMenuItem(label, action) }

func disabled(label string) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, nil)
	it.Disabled = true
	return it
}

func (m *MainWindow) buildMenu() *fyne.MainMenu {
	cmd := fyne.KeyModifierShortcutDefault

	newShow := item(i18n.T("menu.show.new"), m.newShow)
	newShow.Shortcut = shortcut(fyne.KeyN, cmd)
	open := item(i18n.T("menu.show.open"), m.openShowDialog)
	open.Shortcut = shortcut(fyne.KeyO, cmd)
	refs.recent = fyne.NewMenu("")
	recent := item(i18n.T("menu.show.recent"), nil)
	recent.ChildMenu = refs.recent
	refs.save = item(i18n.T("menu.show.save"), func() { m.save(nil) })
	refs.save.Shortcut = shortcut(fyne.KeyS, cmd)
	saveAs := item(i18n.T("menu.show.save_as"), func() { m.saveAs(nil) })
	saveAs.Shortcut = shortcut(fyne.KeyS, cmd|fyne.KeyModifierShift)
	showMenu := fyne.NewMenu(i18n.T("menu.show"), newShow, open, recent, fyne.NewMenuItemSeparator(), refs.save, saveAs)

	addFiles := item(i18n.T("menu.edit.add_files"), m.addFilesDialog)
	addFolder := item(i18n.T("menu.edit.add_folder"), m.addFolderDialog)
	refs.remove = item(i18n.T("menu.edit.remove_cue"), m.removeSelected)
	refs.moveUp = item(i18n.T("menu.edit.move_up"), func() { m.moveSelected(-1) })
	refs.moveDown = item(i18n.T("menu.edit.move_down"), func() { m.moveSelected(+1) })
	newCol := item(i18n.T("menu.edit.new_collection"), m.sidebar.add)
	refs.renameCol = item(i18n.T("menu.edit.rename_collection"), m.sidebar.rename)
	edit := fyne.NewMenu(i18n.T("menu.edit"),
		disabled(i18n.T("menu.edit.undo")), disabled(i18n.T("menu.edit.redo")), fyne.NewMenuItemSeparator(),
		addFiles, addFolder, refs.remove, refs.moveUp, refs.moveDown, fyne.NewMenuItemSeparator(),
		newCol, refs.renameCol)

	refs.toggle = item(i18n.T("menu.playback.toggle"), m.toggleSelected)
	refs.stopCue = item(i18n.T("menu.playback.stop_cue"), func() { m.stopSelected(false) })
	refs.cutCue = item(i18n.T("menu.playback.cut_cue"), func() { m.stopSelected(true) })
	playback := fyne.NewMenu(i18n.T("menu.playback"),
		disabled(i18n.T("menu.playback.go")),
		refs.toggle, refs.stopCue, refs.cutCue, fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.playback.stop_all"), func() { m.exec(core.StopAll{}) }),
		item(i18n.T("menu.playback.cut_all"), func() { m.exec(core.CutAll{}) }),
	)

	refs.device = fyne.NewMenu("")
	device := item(i18n.T("menu.audio.device"), nil)
	device.ChildMenu = refs.device
	refs.buffer = fyne.NewMenu("")
	buffer := item(i18n.T("menu.audio.buffer"), nil)
	buffer.ChildMenu = refs.buffer
	refs.tone = item(i18n.T("menu.audio.test_tone"), func() {
		m.exec(core.SetTestTone{On: !m.audio.TestTone()})
	})
	audio := fyne.NewMenu(i18n.T("menu.audio"), device, buffer, fyne.NewMenuItemSeparator(), refs.tone)

	video := fyne.NewMenu(i18n.T("menu.video"), disabled(i18n.T("menu.video.outputs")))
	tools := fyne.NewMenu(i18n.T("menu.tools"), disabled(i18n.T("menu.tools.loudness")))
	help := fyne.NewMenu(i18n.T("menu.help"), item(i18n.T("menu.help.about"), func() {
		dialog.ShowInformation(i18n.T("app.title"), i18n.T("app.about", m.version), m.win)
	}))

	m.menu = fyne.NewMainMenu(showMenu, edit, playback, audio, video, tools, help)
	m.rebuildDynamicMenus()
	return m.menu
}

// refreshMenu aggiorna voci abilitate e segni di spunta.
func (m *MainWindow) refreshMenu() {
	if m.menu == nil {
		return
	}
	noCue := m.selCueID == ""
	for _, it := range []*fyne.MenuItem{refs.remove, refs.moveUp, refs.moveDown, refs.toggle, refs.stopCue, refs.cutCue} {
		it.Disabled = noCue
	}
	refs.renameCol.Disabled = m.colID == ""
	m.rebuildDynamicMenus()
	m.menu.Refresh()
}

func (m *MainWindow) rebuildDynamicMenus() {
	refs.tone.Checked = m.audio.TestTone()

	// Dispositivi.
	current := m.audio.DeviceID()
	def := item(i18n.T("menu.audio.device_default"), func() { m.exec(core.SetOutputDevice{ID: ""}) })
	def.Checked = current == ""
	items := []*fyne.MenuItem{def, fyne.NewMenuItemSeparator()}
	devs, err := m.audio.Devices()
	if err != nil {
		slog.Error("elenco dispositivi", "err", err)
	}
	for _, d := range devs {
		it := item(d.Name, func() { m.exec(core.SetOutputDevice{ID: d.ID}) })
		it.Checked = current != "" && current == d.ID
		items = append(items, it)
	}
	refs.device.Items = items

	// Buffer.
	buf := m.audio.BufferFrames()
	refs.buffer.Items = refs.buffer.Items[:0]
	for _, n := range core.BufferSizes {
		it := item(i18n.T("menu.audio.buffer_item", n), func() { m.exec(core.SetBufferFrames{Frames: n}) })
		it.Checked = n == buf
		refs.buffer.Items = append(refs.buffer.Items, it)
	}

	// Recenti.
	refs.recent.Items = refs.recent.Items[:0]
	for _, p := range m.recentFiles() {
		refs.recent.Items = append(refs.recent.Items, item(filepath.Base(p), func() { m.askSaveThen(func() { m.openPath(p) }) }))
	}
	if len(refs.recent.Items) == 0 {
		refs.recent.Items = append(refs.recent.Items, disabled(i18n.T("menu.show.recent_empty")))
	}
}
