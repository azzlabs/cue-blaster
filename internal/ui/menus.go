package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

type menuRefs struct {
	recent                                                 *fyne.Menu
	device                                                 *fyne.Menu
	buffer                                                 *fyne.Menu
	tone                                                   *fyne.MenuItem
	save                                                   *fyne.MenuItem
	remove                                                 *fyne.MenuItem
	moveUp                                                 *fyne.MenuItem
	moveDown                                               *fyne.MenuItem
	toggle                                                 *fyne.MenuItem
	stopCue                                                *fyne.MenuItem
	cutCue                                                 *fyne.MenuItem
	renameCol                                              *fyne.MenuItem
	undo                                                   *fyne.MenuItem
	redo                                                   *fyne.MenuItem
	cut                                                    *fyne.MenuItem
	copy                                                   *fyne.MenuItem
	paste                                                  *fyne.MenuItem
	pauseCue                                               *fyne.MenuItem
	prevToggle, prevRoom, prevSettings                     *fyne.MenuItem
	sidebar, inspector                                     *fyne.MenuItem
	cueOnly                                                []*fyne.MenuItem // abilitate solo con una cue selezionata
	scene, light, newOutput                                *fyne.MenuItem
	autoAnalyze, level, settings, relink                   *fyne.MenuItem
	tools                                                  *fyne.Menu       // Strumenti: le voci web cambiano (vedi refreshWebMenu)
	toolsBase                                              []*fyne.MenuItem // voci fisse di Strumenti
	webSep, webToggle, webStatus                           *fyne.MenuItem
	newShow, open, recentItem, addFiles, addFolder, newCol *fyne.MenuItem
	addSlides, addMIDI                                     *fyne.MenuItem
	edits                                                  []*fyne.MenuItem // disattivate in modalità scena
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
	refs.relink = item(i18n.T("menu.show.relink"), m.relinkDialog)
	refs.settings = m.keys.item("show_settings")
	refs.settings.Label = i18n.T("menu.show.settings")
	appSettings := item(i18n.T("menu.show.app_settings"), m.openSettings)
	appSettings.Shortcut = shortcut(fyne.KeyComma, cmd)
	showMenu := fyne.NewMenu(i18n.T("menu.show"), newShow, open, recent, fyne.NewMenuItemSeparator(), refs.save, saveAs,
		fyne.NewMenuItemSeparator(), refs.relink, refs.settings, fyne.NewMenuItemSeparator(), appSettings)

	refs.undo = item(i18n.T("menu.edit.undo"), m.undo)
	refs.undo.Shortcut = &fyne.ShortcutUndo{}
	refs.redo = item(i18n.T("menu.edit.redo"), m.redo)
	refs.redo.Shortcut = shortcut(fyne.KeyZ, cmd|fyne.KeyModifierShift)
	refs.cut = item(i18n.T("menu.edit.cut"), m.cutSelected)
	refs.cut.Shortcut = &fyne.ShortcutCut{}
	refs.copy = item(i18n.T("menu.edit.copy"), m.copySelected)
	refs.copy.Shortcut = &fyne.ShortcutCopy{}
	refs.paste = item(i18n.T("menu.edit.paste"), m.paste)
	refs.paste.Shortcut = &fyne.ShortcutPaste{}
	selectAll := item(i18n.T("menu.edit.select_all"), m.selectAll)
	selectAll.Shortcut = &fyne.ShortcutSelectAll{}

	addFiles := item(i18n.T("menu.edit.add_files"), m.addFilesDialog)
	addFolder := item(i18n.T("menu.edit.add_folder"), m.addFolderDialog)
	addSlides := item(i18n.T("menu.edit.add_slideshow"), m.addSlideshowDialog)
	addMIDI := item(i18n.T("menu.edit.add_midi"), m.addMIDICue)
	refs.remove = m.keys.item("remove")
	refs.moveUp = m.keys.item("move_up")
	refs.moveDown = m.keys.item("move_down")
	rename := m.keys.item("rename")
	selChain := m.keys.item("select_chain")
	newCol := item(i18n.T("menu.edit.new_collection"), m.sidebar.add)
	refs.renameCol = item(i18n.T("menu.edit.rename_collection"), m.sidebar.rename)
	edit := fyne.NewMenu(i18n.T("menu.edit"),
		refs.undo, refs.redo, fyne.NewMenuItemSeparator(),
		refs.cut, refs.copy, refs.paste, selectAll, selChain, fyne.NewMenuItemSeparator(),
		addFiles, addFolder, addSlides, addMIDI, rename, refs.remove, refs.moveUp, refs.moveDown, fyne.NewMenuItemSeparator(),
		newCol, refs.renameCol)

	refs.toggle = m.keys.item("toggle")
	refs.pauseCue = m.keys.item("pause_cue")
	refs.stopCue = m.keys.item("stop_cue")
	refs.cutCue = m.keys.item("cut_cue")
	trimItems := []*fyne.MenuItem{
		m.keys.item("start_here"),
		m.keys.item("end_here"),
		m.keys.item("reset_start"),
		m.keys.item("reset_end"),
		fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.trim.listen_start"), func() { m.audition(false) }),
		item(i18n.T("menu.trim.listen_end"), func() { m.audition(true) }),
	}
	trim := item(i18n.T("menu.trim"), nil)
	trim.ChildMenu = fyne.NewMenu("", trimItems...)
	refs.cueOnly = []*fyne.MenuItem{refs.toggle, refs.pauseCue, refs.stopCue, refs.cutCue, trim, rename, selChain}
	for _, it := range trimItems {
		if !it.IsSeparator {
			refs.cueOnly = append(refs.cueOnly, it)
		}
	}
	goItem := m.keys.item("go")
	playheadHere := m.keys.item("playhead_selection")
	refs.cueOnly = append(refs.cueOnly, playheadHere)
	refs.scene = m.keys.item("scene_mode")
	refs.prevToggle = m.keys.item("preview_toggle")
	playback := fyne.NewMenu(i18n.T("menu.playback"),
		goItem, playheadHere, fyne.NewMenuItemSeparator(),
		refs.toggle, refs.prevToggle, refs.pauseCue, refs.stopCue, refs.cutCue, trim, fyne.NewMenuItemSeparator(),
		m.keys.item("pause_all"),
		m.keys.item("stop_all"),
		m.keys.item("cut_all"),
		m.keys.item("stop_audio"),
		m.keys.item("stop_visual"),
		fyne.NewMenuItemSeparator(),
		refs.scene,
	)
	refs.newShow, refs.open, refs.recentItem, refs.addFiles, refs.addFolder, refs.newCol = newShow, open, recent, addFiles, addFolder, newCol
	refs.addSlides, refs.addMIDI = addSlides, addMIDI

	refs.device = fyne.NewMenu("")
	device := item(i18n.T("menu.audio.device"), nil)
	device.ChildMenu = refs.device
	refs.buffer = fyne.NewMenu("")
	buffer := item(i18n.T("menu.audio.buffer"), nil)
	buffer.ChildMenu = refs.buffer
	refs.tone = item(i18n.T("menu.audio.test_tone"), func() {
		m.exec(core.SetTestTone{On: !m.audio.TestTone()})
	})
	refs.prevSettings = item(i18n.T("menu.audio.preview"), func() { m.openSettingsTab(settingsTabAudio) })
	refs.prevRoom = m.keys.item("preview_room")
	audio := fyne.NewMenu(i18n.T("menu.audio"), device, buffer, fyne.NewMenuItemSeparator(), refs.tone,
		fyne.NewMenuItemSeparator(), refs.prevSettings, refs.prevRoom,
		m.keys.item("preview_up"), m.keys.item("preview_down"))

	refs.light = m.keys.item("toggle_theme")
	refs.sidebar = m.keys.item("toggle_sidebar")
	refs.inspector = m.keys.item("toggle_inspector")
	view := fyne.NewMenu(i18n.T("menu.view"), refs.sidebar, refs.inspector, fyne.NewMenuItemSeparator(), refs.light)

	outputsItem := m.keys.item("outputs_tab")
	bringHere := m.keys.item("bring_here")
	refs.newOutput = item(i18n.T("menu.video.new_output"), func() { m.outputs.add() })
	video := fyne.NewMenu(i18n.T("menu.video"), outputsItem, refs.newOutput, fyne.NewMenuItemSeparator(),
		m.keys.item("identify"), bringHere, fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.video.media_cache"), m.mediaCacheDialog))
	analyze := item(i18n.T("menu.tools.loudness"), nil)
	analyze.ChildMenu = fyne.NewMenu("",
		item(i18n.T("menu.tools.scope_selection"), func() { m.analyze(scopeSelection) }),
		item(i18n.T("menu.tools.scope_collection"), func() { m.analyze(scopeCollection) }),
		item(i18n.T("menu.tools.scope_show"), func() { m.analyze(scopeShow) }),
	)
	refs.level = m.keys.item("level")
	refs.autoAnalyze = item(i18n.T("menu.tools.auto_analyze"), m.toggleAutoAnalyze)
	tools := fyne.NewMenu(i18n.T("menu.tools"), analyze, refs.level, fyne.NewMenuItemSeparator(), refs.autoAnalyze)
	refs.tools, refs.toolsBase = tools, tools.Items
	refs.webSep = fyne.NewMenuItemSeparator()
	refs.webToggle = item("", func() { m.web.toggle() })
	refs.webStatus = item("", func() { m.openSettingsTab(settingsTabNetwork) })
	m.refreshWebMenu()
	help := fyne.NewMenu(i18n.T("menu.help"), m.keys.item("help"), fyne.NewMenuItemSeparator(), item(i18n.T("menu.help.about"), func() {
		dialog.ShowInformation(i18n.T("app.title"), i18n.T("app.about", m.version), m.win)
	}))

	refs.edits = []*fyne.MenuItem{newShow, open, recent, refs.undo, refs.redo, refs.cut, refs.paste,
		addFiles, addFolder, addSlides, addMIDI, rename, refs.remove, refs.moveUp, refs.moveDown, newCol, refs.renameCol, refs.level, refs.relink, refs.newOutput}

	m.menu = fyne.NewMainMenu(showMenu, edit, playback, view, audio, video, tools, help)
	m.rebuildDynamicMenus()
	return m.menu
}

// refreshMenu aggiorna voci abilitate e segni di spunta.
func (m *MainWindow) refreshMenu() {
	if m.menu == nil {
		return
	}
	noCue := m.selCueID == ""
	for _, it := range append([]*fyne.MenuItem{refs.remove, refs.moveUp, refs.moveDown, refs.cut, refs.copy}, refs.cueOnly...) {
		it.Disabled = noCue
	}
	refs.paste.Disabled = len(m.clipboard) == 0 || m.colID == ""
	refs.undo.Disabled = !m.snap.CanUndo
	refs.redo.Disabled = !m.snap.CanRedo
	refs.scene.Checked = m.snap.SceneMode
	refs.light.Checked = themeMode(m.app.Preferences()) == "light"
	refs.sidebar.Checked = !m.app.Preferences().Bool(prefSidebarClosed)
	refs.inspector.Checked = !m.app.Preferences().Bool(prefInspectorClosed)
	refs.autoAnalyze.Checked = m.app.Preferences().BoolWithFallback(PrefLoudnessAuto, true)
	if m.snap.SceneMode {
		for _, it := range refs.edits {
			it.Disabled = true
		}
	} else {
		for _, it := range []*fyne.MenuItem{refs.newShow, refs.open, refs.recentItem, refs.addFiles, refs.addFolder, refs.addSlides, refs.addMIDI, refs.newCol, refs.level, refs.relink, refs.newOutput} {
			it.Disabled = false
		}
	}
	refs.renameCol.Disabled = m.colID == "" || m.snap.SceneMode
	m.refreshWebMenu()
	refs.prevToggle.Disabled = noCue || !m.snap.PreviewOn
	refs.prevRoom.Checked = m.prev.Room()
	ids := m.rebuildDynamicMenus()
	// Senza menu nativi (Windows, Linux) Refresh ricostruisce tutta la barra
	// dei menu dentro la finestra, chiudendo quello aperto; con quelli nativi
	// (macOS) rifà il menu di sistema. Lo si fa solo se qualcosa è cambiato:
	// refreshMenu gira a ogni evento del nucleo, anche a menu aperto.
	if sig := ids + menuSignature(m.menu); sig != m.menuSig {
		m.menuSig = sig
		m.menu.Refresh()
	}
	m.refreshSettings()
}

// refreshWebMenu aggiorna le voci dell'interfaccia web in Strumenti: avvia o
// ferma il server e, se è acceso, una voce con stato e PIN che apre la scheda
// Rete delle impostazioni.
func (m *MainWindow) refreshWebMenu() {
	if refs.tools == nil || m.web == nil {
		return
	}
	on := m.app.Preferences().BoolWithFallback(prefWebEnabled, false)
	refs.webToggle.Label = i18n.T("menu.tools.web_start")
	if on {
		refs.webToggle.Label = i18n.T("menu.tools.web_stop")
	}
	items := append(slices.Clone(refs.toolsBase), refs.webSep, refs.webToggle)
	if st := m.web.menuStatus(); st != "" {
		refs.webStatus.Label = st
		items = append(items, refs.webStatus)
	}
	refs.tools.Items = items
}

// menuSignature riassume voci e stato (abilitata, spuntata) di tutto il menu,
// sottomenu compresi.
func menuSignature(mm *fyne.MainMenu) string {
	var b strings.Builder
	var walk func(*fyne.Menu)
	walk = func(menu *fyne.Menu) {
		b.WriteString(menu.Label)
		b.WriteByte('{')
		for _, it := range menu.Items {
			fmt.Fprintf(&b, "%q%t%t%t", it.Label, it.IsSeparator, it.Disabled, it.Checked)
			if it.ChildMenu != nil {
				walk(it.ChildMenu)
			}
			b.WriteByte(';')
		}
		b.WriteByte('}')
	}
	for _, menu := range mm.Items {
		walk(menu)
	}
	return b.String()
}

// rebuildDynamicMenus rifà le voci di dispositivi, buffer e recenti. Restituisce
// quello che le loro azioni usano oltre all'etichetta (id dei dispositivi,
// percorsi dei recenti): con menuSignature dice se il menu va ricostruito.
func (m *MainWindow) rebuildDynamicMenus() string {
	refs.tone.Checked = m.audio.TestTone()
	var ids strings.Builder

	// Dispositivi (elenco in cache, vedi watchDevices).
	current := m.audio.DeviceID()
	def := item(i18n.T("menu.audio.device_default"), func() { m.exec(core.SetOutputDevice{ID: ""}) })
	def.Checked = current == ""
	items := []*fyne.MenuItem{def, fyne.NewMenuItemSeparator()}
	for _, d := range m.devices {
		fmt.Fprintf(&ids, "%q;", d.ID)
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
		fmt.Fprintf(&ids, "%q;", p)
		refs.recent.Items = append(refs.recent.Items, item(filepath.Base(p), func() { m.askSaveThen(func() { m.openPath(p) }) }))
	}
	if len(refs.recent.Items) == 0 {
		refs.recent.Items = append(refs.recent.Items, disabled(i18n.T("menu.show.recent_empty")))
	}
	return ids.String()
}
