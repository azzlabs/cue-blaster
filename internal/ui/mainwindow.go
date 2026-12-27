// Package ui contiene finestre, pannelli e widget dell'applicazione. La UI
// non tocca mai modello e motore: manda comandi al nucleo (internal/core) e si
// aggiorna dai suoi eventi.
package ui

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

const liveFrameTime = time.Second / 30

// AudioInfo sono le informazioni dell'uscita audio lette dalla UI.
type AudioInfo interface {
	Devices() ([]engine.DeviceInfo, error)
	DeviceID() string
	BufferFrames() int
	TestTone() bool
	TakePeak() float64
	TakeLimiterReduction() float64
	Status() (name string, rate, buffer int, ok bool)
	Stats() (engine.Stats, bool)
}

// PreviewInfo sono le informazioni del preascolto in cuffia lette dalla UI.
type PreviewInfo interface {
	Enabled() bool
	DeviceID() string
	Room() bool
	TakePeak() float64
	TakeLimiterReduction() float64
	Status() (name string, rate int, ok bool)
}

// MainWindow è la finestra principale (vedi specs/05-interfaccia.md#layout).
type MainWindow struct {
	app     fyne.App
	win     fyne.Window
	core    *core.Core
	audio   AudioInfo
	prev    PreviewInfo
	version string

	snap      core.Snapshot
	live      map[string]core.ActiveCue // voci in sala
	livePrev  map[string]core.ActiveCue // voci in cuffia
	colID     string                    // collezione attiva
	selCueID  string                    // cue principale della selezione (ancora per Shift+click)
	sel       map[string]bool           // cue selezionate (contiene selCueID)
	clipboard []show.Cue                // cue copiate
	sections  []*collapsible            // sezioni dell'inspector
	panels    *panels
	tips      *tooltips // tooltip della finestra principale
	helpWin   *helpWindow
	compClip  *show.Compressor // compressore copiato
	eqClip    *show.EQ         // EQ copiato

	menu      *fyne.MainMenu
	menuSig   string              // ultimo stato del menu applicato (vedi refreshMenu)
	devices   []engine.DeviceInfo // dispositivi di uscita (vedi watchDevices)
	sidebar   *collectionsPanel
	outPanel  *outputsPanel
	sideTabs  *container.AppTabs
	outputs   *outputs
	cues      *cueList
	active    *activePanel
	inspector *inspectorPanel
	transport *transportBar
	status    *widget.Label
	warning   string
	warnUntil time.Time
	warnIsErr bool

	lastEsc        time.Time
	shift          bool // Shift premuto (vedi registerKeys)
	keys           *keyMap
	settingsWin    fyne.Window
	settingsUI     *settingsWindow
	ext            *external // MIDI e OSC
	web            *webCtl   // interfaccia web
	statusRight    *fyne.Container
	blinkSeconds   float64 // lampeggio del tempo rimanente (0 = no)
	refreshPending atomic.Bool
	stop           chan struct{}
}

// NewMainWindow costruisce la finestra principale.
func NewMainWindow(app fyne.App, c *core.Core, audio AudioInfo, prev PreviewInfo, version string) *MainWindow {
	m := &MainWindow{
		app:      app,
		win:      app.NewWindow(i18n.T("app.title")),
		core:     c,
		audio:    audio,
		prev:     prev,
		version:  version,
		live:     map[string]core.ActiveCue{},
		livePrev: map[string]core.ActiveCue{},
		sel:      map[string]bool{},
		stop:     make(chan struct{}),
	}
	m.openMediaCache()
	m.devices = m.scanDevices()
	m.snap = c.Snapshot()
	m.tips = newTooltips()
	m.win.SetContent(m.tips.wrap(m.buildContent()))
	m.outputs = newOutputs(m)
	m.initKeys()
	m.startExternal()
	m.startWeb()
	m.loadUIPrefs()
	m.win.SetMainMenu(m.buildMenu())
	m.win.Resize(fyne.NewSize(1280, 800))
	m.win.SetMaster()
	m.registerKeys()
	m.win.SetOnDropped(m.onDropped)
	m.win.SetCloseIntercept(m.confirmClose)

	events := c.Subscribe()
	go m.listen(events)
	go m.runLive()
	go m.watchDevices(slices.Clone(m.devices))
	m.refresh(true)
	return m
}

// Window restituisce la finestra Fyne.
func (m *MainWindow) Window() fyne.Window { return m.win }

// quit chiude l'applicazione senza chiedere conferma.
func (m *MainWindow) quit() {
	close(m.stop)
	m.outputs.close()
	m.ext.close()
	m.web.close()
	m.win.SetCloseIntercept(nil)
	m.win.Close()
}

// ---------------------------------------------------------------- layout

func (m *MainWindow) buildContent() fyne.CanvasObject {
	m.sidebar = newCollectionsPanel(m)
	m.outPanel = newOutputsPanel(m)
	m.sideTabs = container.NewAppTabs(
		container.NewTabItem(i18n.T("sidebar.collections"), m.sidebar.object()),
		container.NewTabItem(i18n.T("sidebar.outputs"), m.outPanel.object()),
	)
	m.sideTabs.OnSelected = func(*container.TabItem) { m.outPanel.refresh() }
	m.cues = newCueList(m)
	m.active = newActivePanel(m)
	m.inspector = newInspectorPanel(m)
	m.transport = newTransportBar(m)

	center := container.NewVSplit(m.cues.object(), m.active.object())
	center.Offset = 0.68
	main := m.buildPanels(m.sideTabs, center, m.inspector.object())

	m.status = widget.NewLabel("")
	m.status.Truncation = fyne.TextTruncateEllipsis
	m.statusRight = container.NewHBox()
	bottom := container.NewVBox(widget.NewSeparator(), m.transport.object(), widget.NewSeparator(),
		container.New(trimVLayout{}, container.NewBorder(nil, nil, nil, m.statusRight, m.status)))
	return container.NewBorder(nil, bottom, nil, nil, main)
}

// ---------------------------------------------------------------- eventi

// listen riceve gli eventi del nucleo e programma un aggiornamento della UI
// (più eventi ravvicinati producono un solo aggiornamento).
func (m *MainWindow) listen(events <-chan core.Event) {
	for {
		select {
		case <-m.stop:
			return
		case ev := <-events:
			switch ev.Kind {
			case core.EvWarning:
				fyne.Do(func() { m.showWarning(ev.Message) })
			case core.EvInfo:
				fyne.Do(func() { m.showInfo(ev.Message) })
			case core.EvShowLoaded:
				fyne.Do(func() { m.refresh(true) })
			default:
				if m.refreshPending.CompareAndSwap(false, true) {
					fyne.Do(func() {
						m.refreshPending.Store(false)
						m.refresh(false)
					})
				}
			}
		}
	}
}

// refresh rilegge lo stato dal nucleo e aggiorna tutti i pannelli. reset
// azzera le selezioni (nuovo show).
func (m *MainWindow) refresh(reset bool) {
	m.snap = m.core.Snapshot()
	cols := m.snap.Show.Collections
	if reset || m.collection() == nil {
		m.colID, m.selCueID = "", ""
		clear(m.sel)
		if len(cols) > 0 {
			m.colID = cols[0].ID
		}
	}
	// La selezione resta solo sulle cue ancora presenti nella collezione attiva.
	col := m.collection()
	for id := range m.sel {
		if col == nil || col.IndexOf(id) < 0 {
			delete(m.sel, id)
		}
	}
	if !m.sel[m.selCueID] {
		m.selCueID = ""
		for _, id := range m.selectedIDs() {
			m.selCueID = id
			break
		}
	}
	m.sidebar.refresh()
	if m.outputs != nil {
		m.outputs.sync(reset)
	}
	m.outPanel.refresh()
	m.cues.refresh()
	m.inspector.refresh()
	m.active.refresh()
	m.transport.refresh()
	m.updateTitle()
	m.refreshStatus()
	m.refreshMenu()
}

func (m *MainWindow) collection() *show.Collection {
	c, _ := m.snap.Show.Collection(m.colID)
	return c
}

func (m *MainWindow) selectCollection(id string) {
	if id == m.colID {
		return
	}
	m.colID, m.selCueID = id, ""
	clear(m.sel)
	if m.outputs != nil {
		m.outputs.syncBackdrops()
	}
	m.cues.refresh()
	m.inspector.refresh()
	m.transport.refresh()
	m.refreshMenu()
}

// selectCue seleziona una sola cue.
func (m *MainWindow) selectCue(id string) {
	clear(m.sel)
	if id != "" {
		m.sel[id] = true
	}
	m.selCueID = id
	m.selectionChanged()
}

// clickCue gestisce il click su una cue: Cmd/Ctrl aggiunge o toglie, Shift
// seleziona l'intervallo dall'ultima cue scelta.
func (m *MainWindow) clickCue(id string, mods fyne.KeyModifier) {
	col := m.collection()
	switch {
	case mods&fyne.KeyModifierShortcutDefault != 0:
		if m.sel[id] && len(m.sel) > 1 {
			delete(m.sel, id)
			if m.selCueID == id {
				m.selCueID = m.selectedIDs()[0]
			}
		} else {
			m.sel[id] = true
			m.selCueID = id
		}
		m.selectionChanged()
	case mods&fyne.KeyModifierShift != 0 && col != nil && m.selCueID != "":
		a, b := col.IndexOf(m.selCueID), col.IndexOf(id)
		if a < 0 || b < 0 {
			m.selectCue(id)
			return
		}
		clear(m.sel)
		for i := min(a, b); i <= max(a, b); i++ {
			m.sel[col.Cues[i].ID] = true
		}
		m.selectionChanged() // l'ancora resta dov'era
	default:
		m.selectCue(id)
	}
}

func (m *MainWindow) selectionChanged() {
	m.cues.refreshSelection()
	m.inspector.refresh()
	m.refreshMenu()
}

// selectedIDs restituisce le cue selezionate nell'ordine della collezione.
func (m *MainWindow) selectedIDs() []string {
	col := m.collection()
	if col == nil {
		return nil
	}
	out := []string{}
	for _, q := range col.Cues {
		if m.sel[q.ID] {
			out = append(out, q.ID)
		}
	}
	return out
}

func (m *MainWindow) updateTitle() {
	name := i18n.T("show.untitled")
	if m.snap.Path != "" {
		name = show.NameFromPath(m.snap.Path)
	}
	if m.snap.Dirty {
		name += " •"
	}
	if m.snap.SceneMode {
		name = "🔒 " + name
	}
	m.win.SetTitle(name + " — " + i18n.T("app.title"))
}

// runLive aggiorna meter, avanzamento e pannello attivi a ~30 Hz.
func (m *MainWindow) runLive() {
	t := time.NewTicker(liveFrameTime)
	defer t.Stop()
	for n := 0; ; n++ {
		select {
		case <-m.stop:
			return
		case now := <-t.C:
			peak := m.audio.TakePeak()
			limit := m.audio.TakeLimiterReduction()
			prevPeak := m.prev.TakePeak()
			prevLimit := m.prev.TakeLimiterReduction()
			live := m.core.Live()
			m.web.s.SetPeak(peak)
			slowTick := n%30 == 0
			fyne.Do(func() {
				m.web.s.SetActiveCollection(m.colID)
				m.live = make(map[string]core.ActiveCue, len(live))
				m.livePrev = map[string]core.ActiveCue{}
				for _, a := range live {
					if a.Preview {
						m.livePrev[a.CueID] = a
					} else {
						m.live[a.CueID] = a
					}
				}
				m.transport.meter.Push(peak, now)
				m.transport.limiter.update(m.snap.Show.Settings.Outputs.Main.Limiter, limit, now)
				if m.snap.PreviewOn {
					m.transport.prevMeter.Push(prevPeak, now)
					m.transport.prevLimiter.update(m.snap.Show.Settings.Outputs.Preview.Limiter, prevLimit, now)
				}
				m.active.update(live, now)
				m.cues.updateLive()
				m.inspector.updateLive()
				m.ext.updateActivity(now)
				m.outPanel.updateOnAir()
				if slowTick {
					m.web.update()
					m.refreshStatus()
					m.outputs.poll()
					m.outputs.updateLatency()
				}
			})
		}
	}
}

// ---------------------------------------------------------------- dispositivi

// devicePollTime è ogni quanto si rilegge l'elenco dei dispositivi audio.
const devicePollTime = 2 * time.Second

// scanDevices elenca i dispositivi di uscita. Su Windows (WASAPI) costa
// diversi millisecondi, di più con molti dispositivi: non va chiamata a ogni
// aggiornamento della UI, che userebbe il thread principale e ritarderebbe
// click e tasti. I menu e le impostazioni leggono m.devices.
func (m *MainWindow) scanDevices() []engine.DeviceInfo {
	devs, err := m.audio.Devices()
	if err != nil {
		slog.Error("elenco dispositivi", "err", err)
	}
	return devs
}

// watchDevices rilegge i dispositivi in background e aggiorna m.devices (e i
// menu) solo quando l'elenco cambia, per esempio collegando una scheda. last è
// l'elenco iniziale (m.devices si legge solo dal thread principale). last è
// l'elenco iniziale (m.devices si legge solo dal thread principale).
func (m *MainWindow) watchDevices(last []engine.DeviceInfo) {
	t := time.NewTicker(devicePollTime)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			devs := m.scanDevices()
			if slices.Equal(devs, last) {
				continue
			}
			last = devs
			fyne.Do(func() { m.setDevices(devs) })
		}
	}
}

// setDevices aggiorna l'elenco dei dispositivi mostrato da menu e impostazioni.
func (m *MainWindow) setDevices(devs []engine.DeviceInfo) {
	m.devices = devs
	m.refreshMenu()
}

// ---------------------------------------------------------------- comandi

// exec esegue un comando e mostra l'eventuale errore.
func (m *MainWindow) exec(cmd core.Command) bool {
	if err := m.core.Execute(cmd); err != nil {
		if errors.Is(err, core.ErrLocked) {
			m.showWarning(i18n.T("warn.locked"))
			return false
		}
		if errors.Is(err, core.ErrNotPlaying) {
			m.showWarning(i18n.T("warn.not_playing"))
			return false
		}
		var ign *core.IgnoredFilesError
		if errors.As(err, &ign) {
			m.showWarning(i18n.T("warn.ignored_files", len(ign.Files)))
			return true
		}
		slog.Warn("comando fallito", "cmd", fmt.Sprintf("%T", cmd), "err", err)
		m.showWarning(err.Error())
		return false
	}
	return true
}

func (m *MainWindow) toggleSelected() {
	if m.selCueID != "" {
		m.exec(core.ToggleCue{ID: m.selCueID})
	}
}

func (m *MainWindow) stopSelected(cut bool) {
	if m.selCueID == "" {
		return
	}
	if cut {
		m.exec(core.CutCue{ID: m.selCueID})
	} else {
		m.exec(core.StopCue{ID: m.selCueID})
	}
}

func (m *MainWindow) removeSelected() {
	ids := m.selectedIDs()
	if len(ids) == 0 {
		return
	}
	active := 0
	for _, id := range ids {
		if m.snap.Active[id] {
			active++
		}
	}
	do := func() {
		next := m.neighbourAfterRemoval(ids)
		if m.exec(core.RemoveCues{IDs: ids}) {
			m.selectCue(next)
		}
	}
	if active > 0 {
		dialog.ShowConfirm(i18n.T("confirm.remove_active.title"), i18n.T("confirm.remove_active.body", active),
			func(ok bool) {
				if ok {
					do()
				}
			}, m.win)
		return
	}
	do()
}

// neighbourAfterRemoval sceglie la cue da selezionare dopo aver tolto ids:
// la prima che segue l'ultima tolta, altrimenti quella prima della prima.
func (m *MainWindow) neighbourAfterRemoval(ids []string) string {
	col := m.collection()
	if col == nil || len(ids) == 0 {
		return ""
	}
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	last := col.IndexOf(ids[len(ids)-1])
	for i := last + 1; i < len(col.Cues); i++ {
		if !gone[col.Cues[i].ID] {
			return col.Cues[i].ID
		}
	}
	for i := col.IndexOf(ids[0]) - 1; i >= 0; i-- {
		if !gone[col.Cues[i].ID] {
			return col.Cues[i].ID
		}
	}
	return ""
}

func (m *MainWindow) moveSelected(delta int) {
	if ids := m.selectedIDs(); len(ids) > 0 {
		m.exec(core.MoveCues{IDs: ids, Delta: delta})
	}
}

func (m *MainWindow) moveSelection(delta int) {
	col := m.collection()
	if col == nil || len(col.Cues) == 0 {
		return
	}
	i := col.IndexOf(m.selCueID)
	switch {
	case i < 0 && delta > 0:
		i = 0
	case i < 0:
		i = len(col.Cues) - 1
	default:
		i = min(max(i+delta, 0), len(col.Cues)-1)
	}
	m.selectCue(col.Cues[i].ID)
	m.cues.scrollTo(i)
}

func (m *MainWindow) onDropped(_ fyne.Position, uris []fyne.URI) {
	paths := make([]string, 0, len(uris))
	for _, u := range uris {
		if u.Scheme() == "file" {
			paths = append(paths, u.Path())
		}
	}
	m.addPaths(paths)
}

func (m *MainWindow) addPaths(paths []string) {
	if len(paths) == 0 || m.colID == "" {
		return
	}
	m.exec(core.AddFiles{CollectionID: m.colID, AfterCueID: m.selCueID, Paths: paths})
}

// addMIDICue aggiunge una cue MIDI dopo la selezionata (vedi
// specs/10-controllo-esterno.md#cue-midi-m11g).
func (m *MainWindow) addMIDICue() {
	if m.colID != "" {
		m.exec(core.AddMIDICue{CollectionID: m.colID, AfterCueID: m.selCueID})
	}
}

func (m *MainWindow) setMaster(db float64) {
	m.exec(core.SetMasterVolume{DB: db})
}

func (m *MainWindow) stepMaster(delta float64) {
	m.setMaster(stepDB(m.snap.Show.Settings.Outputs.Main.VolumeDB, delta))
}

// stepPreviewMaster cambia di delta dB il master della cuffia.
func (m *MainWindow) stepPreviewMaster(delta float64) {
	if m.snap.PreviewOn {
		m.exec(core.SetPreviewVolume{DB: stepDB(m.snap.Show.Settings.Outputs.Preview.VolumeDB, delta)})
	}
}

// stepDB sposta un volume master di delta dB entro la scala del fader (in
// fondo = −∞).
func stepDB(db, delta float64) float64 {
	db = math.Max(masterMinDB, math.Min(masterMaxDB, math.Max(db, masterMinDB)+delta))
	if db <= masterMinDB {
		db = dsp.MinDB
	}
	return db
}

// togglePreviewSelected avvia o ferma in cuffia la cue selezionata.
func (m *MainWindow) togglePreviewSelected() {
	if m.selCueID == "" {
		return
	}
	if !m.snap.PreviewOn {
		m.showWarning(i18n.T("preview.off"))
		return
	}
	m.exec(core.TogglePreviewCue{ID: m.selCueID})
}

// togglePreviewRoom accende o spegne la sala in cuffia.
func (m *MainWindow) togglePreviewRoom() {
	m.exec(core.SetPreviewRoom{On: !m.prev.Room()})
}

// ---------------------------------------------------------------- stato e avvisi

func (m *MainWindow) showWarning(msg string) {
	m.warning, m.warnUntil, m.warnIsErr = msg, time.Now().Add(8*time.Second), true
	m.refreshStatus()
}

// showInfo mostra un messaggio informativo nella barra di stato.
func (m *MainWindow) showInfo(msg string) {
	m.warning, m.warnUntil, m.warnIsErr = msg, time.Now().Add(4*time.Second), false
	m.refreshStatus()
}

func (m *MainWindow) refreshStatus() {
	if m.warning != "" && time.Now().Before(m.warnUntil) {
		if m.warnIsErr {
			m.status.Importance = widget.WarningImportance
			m.status.SetText("⚠ " + m.warning)
		} else {
			m.status.Importance = widget.SuccessImportance
			m.status.SetText(m.warning)
		}
		return
	}
	m.status.Importance = widget.MediumImportance
	name, rate, buf, ok := m.audio.Status()
	if !ok {
		m.status.SetText(i18n.T("status.no_device"))
		return
	}
	text := ""
	if m.outputs != nil {
		if v := m.outputs.statusText(); v != "" {
			text = v + " · "
		}
	}
	if pr := m.snap.Analysis; pr.Total > 0 {
		text = i18n.T("status.analysis", pr.Done, pr.Total) + " · "
	}
	text += i18n.T("status.device", name, rate, buf)
	if pname, prate, ok := m.prev.Status(); ok {
		text += " · " + i18n.T("status.preview_device", pname, prate)
	}
	text += " · " + i18n.T("status.voices", len(m.live))
	if s, ok := m.audio.Stats(); ok {
		text += " · " + i18n.T("status.driver", s.Late, float64(s.MaxInterval)/float64(time.Millisecond))
	}
	m.status.SetText(text)
}

// ---------------------------------------------------------------- tastiera

func (m *MainWindow) registerKeys() {
	c := m.win.Canvas()
	// Fyne non crea scorciatoie con il solo Shift (Shift+lettera arriva come
	// tasto semplice): lo stato di Shift si segue a mano.
	if dc, ok := c.(desktop.Canvas); ok {
		dc.SetOnKeyDown(func(e *fyne.KeyEvent) {
			if e.Name == desktop.KeyShiftLeft || e.Name == desktop.KeyShiftRight {
				m.shift = true
			}
		})
		dc.SetOnKeyUp(func(e *fyne.KeyEvent) {
			if e.Name == desktop.KeyShiftLeft || e.Name == desktop.KeyShiftRight {
				m.shift = false
			}
		})
	}
	c.SetOnTypedKey(func(e *fyne.KeyEvent) { m.keys.typed(e.Name, m.shift, false) })
	for i, k := range []fyne.KeyName{fyne.Key1, fyne.Key2, fyne.Key3, fyne.Key4, fyne.Key5, fyne.Key6, fyne.Key7, fyne.Key8, fyne.Key9} {
		c.AddShortcut(&desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierShortcutDefault},
			func(fyne.Shortcut) { m.selectCollectionN(i) })
	}
	m.keys.apply()

	// Su macOS le scorciatoie dei menu le gestisce il menu nativo; altrove
	// vanno registrate anche sulla finestra (quelle fisse: le azioni
	// rimappabili le registra keyMap).
	if runtime.GOOS != "darwin" {
		for _, menu := range m.menu.Items {
			for _, it := range menu.Items {
				if it.Shortcut != nil && it.Action != nil && !m.keys.managed(it) {
					action := it.Action
					c.AddShortcut(it.Shortcut, func(fyne.Shortcut) { action() })
				}
			}
		}
	}
}

// ---------------------------------------------------------------- chiusura

func (m *MainWindow) confirmClose() {
	switch {
	case m.snap.Dirty:
		m.askSaveThen(func() { m.quit() })
	case len(m.snap.Active) > 0 && m.app.Preferences().BoolWithFallback(prefConfirmQuit, true):
		dialog.ShowConfirm(i18n.T("confirm.quit_active.title"), i18n.T("confirm.quit_active.body"),
			func(ok bool) {
				if ok {
					m.quit()
				}
			}, m.win)
	default:
		m.quit()
	}
}

// fileName restituisce il nome del file dello show per i messaggi.
func (m *MainWindow) fileName() string {
	if m.snap.Path == "" {
		return i18n.T("show.untitled")
	}
	return filepath.Base(m.snap.Path)
}

// PreviewDeviceLost avvisa che il dispositivo della cuffia è sparito (il
// preascolto è già spento).
func (m *MainWindow) PreviewDeviceLost(name string) {
	fyne.Do(func() {
		slog.Warn("dispositivo della cuffia perso", "device", name)
		m.showWarning(i18n.T("status.preview_lost", name))
	})
}

// DeviceLost gestisce la scomparsa del dispositivo audio (chiamata da
// un'altra goroutine): si passa al predefinito.
func (m *MainWindow) DeviceLost(name string) {
	fyne.Do(func() {
		slog.Warn("dispositivo audio perso", "device", name)
		if m.exec(core.SetOutputDevice{ID: ""}) {
			m.showWarning(i18n.T("status.device_lost", name))
		}
	})
}

// DevSelectFirst seleziona la prima cue della collezione attiva (solo
// sviluppo: screenshot dell'inspector).
func (m *MainWindow) DevSelectFirst(scrollBottom bool) {
	m.DevSelectFirstAt(map[bool]string{true: "comp"}[scrollBottom])
}

// DevSelectFirstAt seleziona la prima cue e scorre l'inspector fino alla
// sezione indicata ("comp", "eq"; "" = in cima). Solo sviluppo.
func (m *MainWindow) DevSelectFirstAt(section string) {
	fyne.Do(func() {
		if c := m.collection(); c != nil && len(c.Cues) > 0 {
			m.selectCue(c.Cues[0].ID)
		}
	})
	if section != "" {
		time.Sleep(500 * time.Millisecond)
		fyne.Do(func() {
			target := m.inspector.comp.root
			if section == "eq" {
				target = m.inspector.eq.root
			}
			m.inspector.scroll.ScrollToOffset(fyne.NewPos(0, target.Position().Y))
		})
	}
}

// ---------------------------------------------------------------- playhead e GO

// goActive: GO sulla collezione attiva.
func (m *MainWindow) goActive() {
	if m.colID == "" {
		return
	}
	if err := m.core.Execute(core.Go{CollectionID: m.colID}); err != nil {
		if errors.Is(err, core.ErrEndOfList) {
			m.showWarning(i18n.T("warn.end_of_list"))
		} else {
			m.showWarning(err.Error())
		}
	}
	m.scrollToPlayhead()
}

func (m *MainWindow) movePlayhead(delta int) {
	if m.colID != "" {
		m.exec(core.MovePlayhead{CollectionID: m.colID, Delta: delta})
		m.scrollToPlayhead()
	}
}

func (m *MainWindow) playheadToSelection() {
	if m.colID != "" && m.selCueID != "" {
		m.exec(core.SetPlayhead{CollectionID: m.colID, CueID: m.selCueID})
	}
}

// playheadCue restituisce la cue sotto il playhead della collezione attiva.
func (m *MainWindow) playheadCue() *show.Cue {
	col := m.collection()
	if col == nil {
		return nil
	}
	id := m.snap.Playheads[col.ID]
	if i := col.IndexOf(id); i >= 0 {
		return col.Cues[i]
	}
	return nil
}

func (m *MainWindow) scrollToPlayhead() {
	snap := m.core.Snapshot()
	col, _ := snap.Show.Collection(m.colID)
	if col == nil {
		return
	}
	if i := col.IndexOf(snap.Playheads[col.ID]); i >= 0 {
		m.cues.scrollTo(i)
	}
}

func (m *MainWindow) selectCollectionN(i int) {
	if cols := m.snap.Show.Collections; i < len(cols) {
		m.selectCollection(cols[i].ID)
		m.sidebar.refresh()
	}
}

func (m *MainWindow) toggleSceneMode() {
	m.exec(core.SetSceneMode{On: !m.snap.SceneMode})
}

// loadUIPrefs rilegge le impostazioni usate a ogni fotogramma.
func (m *MainWindow) loadUIPrefs() {
	m.blinkSeconds = m.app.Preferences().FloatWithFallback(prefBlinkSeconds, defaultBlink)
}

// StartUp apre lo show iniziale: quello passato (path), altrimenti l'ultimo
// se richiesto dalle impostazioni, altrimenti propone il recupero dello show
// senza nome. Poi, se richiesto, entra in modalità scena.
func (m *MainWindow) StartUp(path string) {
	p := m.app.Preferences()
	then := func() { // dopo l'apertura: in modalità scena l'apertura è bloccata
		if p.Bool(PrefStartInScene) {
			m.exec(core.SetSceneMode{On: true})
		}
	}
	recent := m.recentFiles()
	if path == "" && p.Bool(PrefReopenLast) && len(recent) > 0 {
		if _, err := os.Stat(recent[0]); err == nil {
			path = recent[0]
		}
	}
	if path != "" {
		m.openPathThen(path, then)
	} else {
		m.checkUntitledRecoveryThen(then)
	}
}
