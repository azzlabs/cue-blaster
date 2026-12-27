package ui

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Remappable keyboard shortcuts (see specs/05-interface.md#keyboard-shortcuts).
//
// Fyne delivers keys in two ways: combinations with Ctrl/Cmd/Alt as
// shortcuts (they work even while typing in a field), other keys
// (with Shift too, tracked by hand) as plain keys, only when the focus
// is not on a field. Actions that have a menu item put their
// combination on the item (on macOS the native menu handles it); the others
// register it on the window.

// keyBinding is a key with its modifiers.
type keyBinding struct {
	Key  fyne.KeyName
	Mods fyne.KeyModifier
}

const modsShortcut = fyne.KeyModifierControl | fyne.KeyModifierAlt | fyne.KeyModifierSuper

func kb(key fyne.KeyName, mods fyne.KeyModifier) keyBinding { return keyBinding{key, mods} }

// isShortcut: the combination arrives as a shortcut (Ctrl, Cmd or Alt).
func (b keyBinding) isShortcut() bool { return b.Mods&modsShortcut != 0 }

func (b keyBinding) shortcut() fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: b.Key, Modifier: b.Mods}
}

var keyLabels = map[fyne.KeyName]string{
	fyne.KeySpace: "key.space", fyne.KeyReturn: "key.return", fyne.KeyEnter: "key.enter",
	fyne.KeyEscape: "key.escape", fyne.KeyDelete: "key.delete", fyne.KeyBackspace: "key.backspace",
	fyne.KeyTab: "key.tab", fyne.KeyHome: "key.home", fyne.KeyEnd: "key.end",
	fyne.KeyPageUp: "key.page_up", fyne.KeyPageDown: "key.page_down", fyne.KeyInsert: "key.insert",
}

var keySymbols = map[fyne.KeyName]string{
	fyne.KeyUp: "↑", fyne.KeyDown: "↓", fyne.KeyLeft: "←", fyne.KeyRight: "→",
	fyne.KeyComma: ",", fyne.KeyPeriod: ".", fyne.KeyMinus: "-", fyne.KeyEqual: "=",
	fyne.KeySlash: "/", fyne.KeyBackslash: "\\", fyne.KeySemicolon: ";", fyne.KeyApostrophe: "'",
	fyne.KeyLeftBracket: "[", fyne.KeyRightBracket: "]", fyne.KeyBackTick: "`",
}

// String writes the combination for the user: symbols on macOS (⌃⌥⇧⌘S),
// names elsewhere (Ctrl+Alt+Shift+S).
func (b keyBinding) String() string {
	key := string(b.Key)
	if l, ok := keyLabels[b.Key]; ok {
		key = i18n.T(l)
	} else if s, ok := keySymbols[b.Key]; ok {
		key = s
	}
	mods := b.Mods
	if runtime.GOOS == "darwin" {
		var sb strings.Builder
		for _, x := range []struct {
			m fyne.KeyModifier
			s string
		}{{fyne.KeyModifierControl, "⌃"}, {fyne.KeyModifierAlt, "⌥"}, {fyne.KeyModifierShift, "⇧"}, {fyne.KeyModifierSuper, "⌘"}} {
			if mods&x.m != 0 {
				sb.WriteString(x.s)
			}
		}
		return sb.String() + key
	}
	var parts []string
	for _, x := range []struct {
		m fyne.KeyModifier
		s string
	}{{fyne.KeyModifierControl, "Ctrl"}, {fyne.KeyModifierAlt, "Alt"}, {fyne.KeyModifierShift, "Shift"}, {fyne.KeyModifierSuper, "Super"}} {
		if mods&x.m != 0 {
			parts = append(parts, x.s)
		}
	}
	return strings.Join(append(parts, key), "+")
}

func bindingsText(bs []keyBinding) string {
	if len(bs) == 0 {
		return "—"
	}
	var parts []string
	for _, b := range bs {
		// The keypad Enter always comes with Enter: no need to show it.
		if b.Key == fyne.KeyEnter && slices.Contains(bs, kb(fyne.KeyReturn, b.Mods)) {
			continue
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, " / ")
}

// keyAction is an action that can be bound to a key.
type keyAction struct {
	id     string
	group  string // section in the settings list
	def    []keyBinding
	run    func()
	output bool // works from the output window too
	items  []*fyne.MenuItem
}

func (a *keyAction) label() string { return i18n.T("action." + a.id) }

// labelOr returns the action's label, or id if the action does not exist
// (e.g. MIDI faders, which are not shortcuts).
func (a *keyAction) labelOr(id string) string {
	if a == nil {
		return actionLabel(id)
	}
	return a.label()
}

// actionLabel is the label of an action by id.
func actionLabel(id string) string { return i18n.T("action." + id) }

// keyMap is the list of actions with the current combinations.
type keyMap struct {
	m       *MainWindow
	actions []*keyAction
	byID    map[string]*keyAction
	cur     map[string][]keyBinding
	added   []fyne.Shortcut // shortcuts registered on the window
	learn   bool            // "Learn" in progress: no shortcuts from the menu
}

// reservedKeys are fixed combinations (standard menus and collections).
func reservedKeys() []keyBinding {
	cmd := fyne.KeyModifierShortcutDefault
	out := []keyBinding{}
	for _, k := range []fyne.KeyName{fyne.KeyN, fyne.KeyO, fyne.KeyS, fyne.KeyZ, fyne.KeyX, fyne.KeyC, fyne.KeyV, fyne.KeyA, fyne.KeyComma,
		fyne.Key1, fyne.Key2, fyne.Key3, fyne.Key4, fyne.Key5, fyne.Key6, fyne.Key7, fyne.Key8, fyne.Key9} {
		out = append(out, kb(k, cmd))
	}
	return append(out, kb(fyne.KeyS, cmd|fyne.KeyModifierShift), kb(fyne.KeyZ, cmd|fyne.KeyModifierShift))
}

func (m *MainWindow) initKeys() {
	cmd := fyne.KeyModifierShortcutDefault
	shift, alt := fyne.KeyModifierShift, fyne.KeyModifierAlt
	k := &keyMap{m: m, byID: map[string]*keyAction{}}
	add := func(group, id string, run func(), output bool, def ...keyBinding) {
		a := &keyAction{id: id, group: group, def: def, run: run, output: output}
		k.actions = append(k.actions, a)
		k.byID[id] = a
	}
	const play, edit, view = "playback", "edit", "view"
	add(play, "go", m.goActive, true, kb(fyne.KeySpace, 0))
	add(play, "toggle", m.toggleSelected, false, kb(fyne.KeyReturn, 0), kb(fyne.KeyEnter, 0))
	add(play, "playhead_selection", m.playheadToSelection, false, kb(fyne.KeyReturn, shift), kb(fyne.KeyEnter, shift))
	add(play, "playhead_up", func() { m.movePlayhead(-1) }, false, kb(fyne.KeyUp, shift))
	add(play, "playhead_down", func() { m.movePlayhead(+1) }, false, kb(fyne.KeyDown, shift))
	add(play, "stop_cue", func() { m.stopSelected(false) }, false, kb(fyne.KeyS, 0))
	add(play, "cut_cue", func() { m.stopSelected(true) }, false, kb(fyne.KeyS, shift))
	add(play, "pause_cue", m.pauseSelected, false, kb(fyne.KeyP, 0))
	add(play, "pause_all", func() { m.exec(core.PauseAll{}) }, true, kb(fyne.KeyP, shift))
	add(play, "stop_all", m.panic, true, kb(fyne.KeyEscape, 0))
	add(play, "cut_all", func() { m.exec(core.CutAll{}) }, true)
	add(play, "stop_audio", func() { m.exec(core.StopAudio{}) }, true)
	add(play, "stop_visual", func() { m.exec(core.StopVisual{}) }, true)
	add(play, "slide_prev", func() { m.exec(core.StepSlideshow{Delta: -1}) }, true)
	add(play, "slide_next", func() { m.exec(core.StepSlideshow{Delta: 1}) }, true)
	add(play, "master_up", func() { m.stepMaster(+1) }, false, kb(fyne.KeyUp, cmd))
	add(play, "master_down", func() { m.stepMaster(-1) }, false, kb(fyne.KeyDown, cmd))
	add(play, "preview_toggle", m.togglePreviewSelected, false, kb(fyne.KeyReturn, alt), kb(fyne.KeyEnter, alt))
	add(play, "preview_up", func() { m.stepPreviewMaster(+1) }, false, kb(fyne.KeyUp, cmd|shift))
	add(play, "preview_down", func() { m.stepPreviewMaster(-1) }, false, kb(fyne.KeyDown, cmd|shift))
	add(play, "preview_room", m.togglePreviewRoom, false)
	add(play, "scene_mode", m.toggleSceneMode, false)
	add(edit, "select_up", func() { m.moveSelection(-1) }, false, kb(fyne.KeyUp, 0))
	add(edit, "select_down", func() { m.moveSelection(+1) }, false, kb(fyne.KeyDown, 0))
	add(edit, "move_up", func() { m.moveSelected(-1) }, false, kb(fyne.KeyUp, alt))
	add(edit, "move_down", func() { m.moveSelected(+1) }, false, kb(fyne.KeyDown, alt))
	add(edit, "rename", func() { m.renameCue(m.selCueID) }, false, kb(fyne.KeyF2, 0))
	add(edit, "select_chain", func() { m.selectChain(m.selCueID) }, false)
	add(edit, "remove", m.removeSelected, false, kb(fyne.KeyDelete, 0), kb(fyne.KeyBackspace, 0))
	add(edit, "start_here", func() { m.setPointHere(false) }, false, kb(fyne.KeyI, 0))
	add(edit, "end_here", func() { m.setPointHere(true) }, false, kb(fyne.KeyO, 0))
	add(edit, "reset_start", func() { m.resetPoint(false) }, false, kb(fyne.KeyI, alt))
	add(edit, "reset_end", func() { m.resetPoint(true) }, false, kb(fyne.KeyO, alt))
	add(edit, "level", m.levelDialog, false, kb(fyne.KeyL, cmd|shift))
	add(edit, "show_settings", m.showSettingsDialog, false, kb(fyne.KeyComma, cmd|shift))
	add(view, "outputs_tab", func() { m.showSidebarTab(1) }, false, kb(fyne.KeyV, cmd|shift))
	add(view, "toggle_sidebar", m.toggleSidebar, false)
	add(view, "toggle_inspector", m.toggleInspector, false)
	add(view, "bring_here", func() { m.outputs.bringAllHere() }, false, kb(fyne.KeyH, cmd|alt))
	add(view, "identify", func() { m.outputs.identify() }, false)
	add(view, "toggle_theme", m.toggleTheme, false)
	add(view, "help", m.openHelp, false, kb(fyne.KeyF1, 0))
	k.load()
	m.keys = k
}

func (k *keyMap) load() {
	k.cur = map[string][]keyBinding{}
	for _, a := range k.actions {
		k.cur[a.id] = a.def
	}
	var saved map[string][]keyBinding
	if err := json.Unmarshal([]byte(k.m.app.Preferences().String(prefKeys)), &saved); err == nil {
		for id, bs := range saved {
			if _, ok := k.byID[id]; ok {
				k.cur[id] = bs
			}
		}
	}
}

// save saves only the actions that differ from the default.
func (k *keyMap) save() {
	out := map[string][]keyBinding{}
	for _, a := range k.actions {
		if !slices.Equal(k.cur[a.id], a.def) {
			out[a.id] = k.cur[a.id]
		}
	}
	data, _ := json.Marshal(out)
	k.m.app.Preferences().SetString(prefKeys, string(data))
}

// set binds action id to b (nil = no key) and removes it from the others.
func (k *keyMap) set(id string, b *keyBinding) {
	if b == nil {
		k.cur[id] = nil
	} else {
		for other, bs := range k.cur {
			k.cur[other] = slices.DeleteFunc(slices.Clone(bs), func(x keyBinding) bool { return x == *b })
		}
		k.cur[id] = []keyBinding{*b}
		if b.Key == fyne.KeyReturn { // numeric keypad Enter together with Enter
			k.cur[id] = append(k.cur[id], kb(fyne.KeyEnter, b.Mods))
		}
	}
	k.save()
	k.apply()
}

func (k *keyMap) reset(id string) {
	if id == "" {
		k.m.app.Preferences().SetString(prefKeys, "")
		k.load()
	} else {
		a := k.byID[id]
		for other, bs := range k.cur { // the default becomes free again
			if other != id {
				k.cur[other] = slices.DeleteFunc(slices.Clone(bs), func(x keyBinding) bool { return slices.Contains(a.def, x) })
			}
		}
		k.cur[id] = a.def
		k.save()
	}
	k.apply()
}

// owner returns the action bound to b ("" if none).
func (k *keyMap) owner(b keyBinding) *keyAction {
	for _, a := range k.actions {
		if slices.Contains(k.cur[a.id], b) {
			return a
		}
	}
	return nil
}

// item creates the menu item of action id (label and shortcut follow
// the current combinations).
func (k *keyMap) item(id string) *fyne.MenuItem {
	a := k.byID[id]
	it := fyne.NewMenuItem(a.label(), a.run)
	a.items = append(a.items, it)
	k.decorate(a, it)
	return it
}

// contextItem creates an item for a context menu (not registered).
func (k *keyMap) contextItem(id string, run func()) *fyne.MenuItem {
	a := k.byID[id]
	it := fyne.NewMenuItem(a.label(), run)
	k.decorate(a, it)
	return it
}

// decorate puts the combination on the item: as a menu shortcut if it has
// Ctrl/Cmd/Alt, otherwise in brackets in the label.
func (k *keyMap) decorate(a *keyAction, it *fyne.MenuItem) {
	it.Label, it.Shortcut = a.label(), nil
	bs := k.cur[a.id]
	if len(bs) == 0 {
		return
	}
	if b := bs[0]; b.isShortcut() {
		if !k.learn {
			it.Shortcut = b.shortcut()
		}
		return
	}
	it.Label += "  (" + bs[0].String() + ")"
}

// tip is the tooltip text for action id: name and first combination
// assigned, if any (e.g. "Stop all (Esc)").
func (k *keyMap) tip(id string) string { return k.tipWith(id, actionLabel(id)) }

// tipWith is like tip but with a chosen text instead of the action name.
func (k *keyMap) tipWith(id, label string) string {
	if bs := k.cur[id]; len(bs) > 0 {
		return label + " (" + bs[0].String() + ")"
	}
	return label
}

// apply updates menus and window shortcuts.
func (k *keyMap) apply() {
	c := k.m.win.Canvas()
	for _, s := range k.added {
		c.RemoveShortcut(s)
	}
	k.added = k.added[:0]
	for _, a := range k.actions {
		for _, it := range a.items {
			k.decorate(a, it)
		}
		for i, b := range k.cur[a.id] {
			// The first combination of an action with a menu item is handled by the menu.
			if !b.isShortcut() || (i == 0 && len(a.items) > 0) {
				continue
			}
			run := a.run
			s := b.shortcut()
			c.AddShortcut(s, func(fyne.Shortcut) {
				if !k.learn {
					run()
				}
			})
			k.added = append(k.added, s)
		}
	}
	if k.m.menu != nil {
		k.m.menu.Refresh()
	}
}

// managed reports whether the menu item belongs to a remappable action.
func (k *keyMap) managed(it *fyne.MenuItem) bool {
	for _, a := range k.actions {
		if slices.Contains(a.items, it) {
			return true
		}
	}
	return false
}

// setLearning suspends the shortcuts (native menu ones too) while
// a new combination is being recorded.
func (k *keyMap) setLearning(on bool) {
	k.learn = on
	k.apply()
}

// typed runs the action bound to a plain key (with or without Shift).
// output: only the actions allowed from the output window.
func (k *keyMap) typed(key fyne.KeyName, shift, output bool) bool {
	if k.learn {
		return false
	}
	b := kb(key, 0)
	if shift {
		b.Mods = fyne.KeyModifierShift
	}
	a := k.owner(b)
	if a == nil || (output && !a.output) {
		return false
	}
	a.run()
	return true
}

// ---------------------------------------------------------------- stop all

// panic: stop all with the panic fade; pressed twice within the
// configured window (if enabled) it becomes a hard stop.
func (m *MainWindow) panic() {
	p := m.app.Preferences()
	now := time.Now()
	window := time.Duration(p.FloatWithFallback(prefDoubleWindow, defaultDouble) * float64(time.Second))
	if p.BoolWithFallback(prefDoubleStop, true) && now.Sub(m.lastEsc) < window {
		m.exec(core.CutAll{})
		m.lastEsc = time.Time{}
		return
	}
	m.lastEsc = now
	m.exec(core.StopAll{})
}

// escapeFromField: Esc in an inspector field applies the value, leaves
// the field and runs the action bound to Esc (stop all by default).
func (m *MainWindow) escapeFromField() {
	if m.keys != nil {
		m.keys.typed(fyne.KeyEscape, false, false)
	}
}
