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
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Scorciatoie da tastiera rimappabili (vedi specs/05-interfaccia.md#scorciatoie-da-tastiera).
//
// Fyne consegna i tasti in due modi: le combinazioni con Ctrl/Cmd/Alt come
// scorciatoie (funzionano anche mentre si scrive in un campo), gli altri tasti
// (anche con Shift, seguito a mano) come tasti semplici, solo quando il focus
// non è su un campo. Le azioni che hanno una voce di menu mettono la loro
// combinazione nella voce (su macOS la gestisce il menu nativo); le altre la
// registrano sulla finestra.

// keyBinding è un tasto con i suoi modificatori.
type keyBinding struct {
	Key  fyne.KeyName
	Mods fyne.KeyModifier
}

const modsShortcut = fyne.KeyModifierControl | fyne.KeyModifierAlt | fyne.KeyModifierSuper

func kb(key fyne.KeyName, mods fyne.KeyModifier) keyBinding { return keyBinding{key, mods} }

// isShortcut: la combinazione arriva come scorciatoia (Ctrl, Cmd o Alt).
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

// String scrive la combinazione per l'utente: simboli su macOS (⌃⌥⇧⌘S),
// nomi altrove (Ctrl+Alt+Shift+S).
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
		// L'Invio del tastierino accompagna sempre Invio: non serve mostrarlo.
		if b.Key == fyne.KeyEnter && slices.Contains(bs, kb(fyne.KeyReturn, b.Mods)) {
			continue
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, " / ")
}

// keyAction è un'azione che si può legare a un tasto.
type keyAction struct {
	id     string
	group  string // sezione nella lista delle impostazioni
	def    []keyBinding
	run    func()
	output bool // vale anche dalla finestra di uscita
	items  []*fyne.MenuItem
}

func (a *keyAction) label() string { return i18n.T("action." + a.id) }

// labelOr restituisce l'etichetta dell'azione, o id se l'azione non esiste
// (es. i fader MIDI, che non sono scorciatoie).
func (a *keyAction) labelOr(id string) string {
	if a == nil {
		return actionLabel(id)
	}
	return a.label()
}

// actionLabel è l'etichetta di un'azione per id.
func actionLabel(id string) string { return i18n.T("action." + id) }

// keyMap è l'elenco delle azioni con le combinazioni correnti.
type keyMap struct {
	m       *MainWindow
	actions []*keyAction
	byID    map[string]*keyAction
	cur     map[string][]keyBinding
	added   []fyne.Shortcut // scorciatoie registrate sulla finestra
	learn   bool            // "Impara" in corso: niente scorciatoie dal menu
}

// reservedKeys sono combinazioni fisse (menu standard e collezioni).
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

// save salva solo le azioni diverse dal default.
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

// set lega l'azione id a b (nil = nessun tasto) e la toglie dalle altre.
func (k *keyMap) set(id string, b *keyBinding) {
	if b == nil {
		k.cur[id] = nil
	} else {
		for other, bs := range k.cur {
			k.cur[other] = slices.DeleteFunc(slices.Clone(bs), func(x keyBinding) bool { return x == *b })
		}
		k.cur[id] = []keyBinding{*b}
		if b.Key == fyne.KeyReturn { // Invio della tastiera numerica insieme a Invio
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
		for other, bs := range k.cur { // il default torna libero
			if other != id {
				k.cur[other] = slices.DeleteFunc(slices.Clone(bs), func(x keyBinding) bool { return slices.Contains(a.def, x) })
			}
		}
		k.cur[id] = a.def
		k.save()
	}
	k.apply()
}

// owner restituisce l'azione legata a b ("" se nessuna).
func (k *keyMap) owner(b keyBinding) *keyAction {
	for _, a := range k.actions {
		if slices.Contains(k.cur[a.id], b) {
			return a
		}
	}
	return nil
}

// item crea la voce di menu dell'azione id (etichetta e scorciatoia seguono
// le combinazioni correnti).
func (k *keyMap) item(id string) *fyne.MenuItem {
	a := k.byID[id]
	it := fyne.NewMenuItem(a.label(), a.run)
	a.items = append(a.items, it)
	k.decorate(a, it)
	return it
}

// contextItem crea una voce per un menu contestuale (non registrata).
func (k *keyMap) contextItem(id string, run func()) *fyne.MenuItem {
	a := k.byID[id]
	it := fyne.NewMenuItem(a.label(), run)
	k.decorate(a, it)
	return it
}

// decorate mette la combinazione nella voce: come scorciatoia del menu se ha
// Ctrl/Cmd/Alt, altrimenti tra parentesi nell'etichetta.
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

// tip è il testo di un tooltip per l'azione id: nome e prima combinazione
// assegnata, se c'è (es. "Stop di tutto (Esc)").
func (k *keyMap) tip(id string) string { return k.tipWith(id, actionLabel(id)) }

// tipWith è come tip ma con un testo a scelta al posto del nome dell'azione.
func (k *keyMap) tipWith(id, label string) string {
	if bs := k.cur[id]; len(bs) > 0 {
		return label + " (" + bs[0].String() + ")"
	}
	return label
}

// apply aggiorna menu e scorciatoie della finestra.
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
			// La prima combinazione di un'azione con voce di menu la gestisce il menu.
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

// managed dice se la voce di menu appartiene a un'azione rimappabile.
func (k *keyMap) managed(it *fyne.MenuItem) bool {
	for _, a := range k.actions {
		if slices.Contains(a.items, it) {
			return true
		}
	}
	return false
}

// setLearning sospende le scorciatoie (anche quelle del menu nativo) mentre
// si registra una nuova combinazione.
func (k *keyMap) setLearning(on bool) {
	k.learn = on
	k.apply()
}

// typed esegue l'azione legata a un tasto semplice (con o senza Shift).
// output: solo le azioni ammesse dalla finestra di uscita.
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

// ---------------------------------------------------------------- stop tutto

// panic: stop tutto con il fade di panico; premuto due volte entro la
// finestra impostata (se attivo) diventa uno stop secco.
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

// escapeFromField: Esc in un campo dell'inspector applica il valore, esce
// dal campo ed esegue l'azione legata a Esc (di default stop tutto).
func (m *MainWindow) escapeFromField() {
	if m.keys != nil {
		m.keys.typed(fyne.KeyEscape, false, false)
	}
}
