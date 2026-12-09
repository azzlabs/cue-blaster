// Package ui contiene finestre, pannelli e widget dell'applicazione. La UI
// non tocca mai modello e motore: manda comandi al nucleo (internal/core) e si
// aggiorna dai suoi eventi.
package ui

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"path/filepath"
	"runtime"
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

const (
	liveFrameTime  = time.Second / 30
	panicDoubleTap = time.Second
)

// AudioInfo sono le informazioni dell'uscita audio lette dalla UI.
type AudioInfo interface {
	Devices() ([]engine.DeviceInfo, error)
	DeviceID() string
	BufferFrames() int
	TestTone() bool
	TakePeak() float64
	Status() (name string, rate, buffer int, ok bool)
	Stats() (engine.Stats, bool)
}

// MainWindow è la finestra principale (vedi specs/05-interfaccia.md#layout).
type MainWindow struct {
	app     fyne.App
	win     fyne.Window
	core    *core.Core
	audio   AudioInfo
	version string

	snap     core.Snapshot
	live     map[string]core.ActiveCue
	colID    string // collezione attiva
	selCueID string // cue selezionata

	menu      *fyne.MainMenu
	sidebar   *collectionsPanel
	cues      *cueList
	active    *activePanel
	inspector *inspectorPanel
	transport *transportBar
	status    *widget.Label
	warning   string
	warnUntil time.Time

	lastEsc        time.Time
	refreshPending atomic.Bool
	stop           chan struct{}
}

// NewMainWindow costruisce la finestra principale.
func NewMainWindow(app fyne.App, c *core.Core, audio AudioInfo, version string) *MainWindow {
	m := &MainWindow{
		app:     app,
		win:     app.NewWindow(i18n.T("app.title")),
		core:    c,
		audio:   audio,
		version: version,
		live:    map[string]core.ActiveCue{},
		stop:    make(chan struct{}),
	}
	m.snap = c.Snapshot()
	m.win.SetContent(m.buildContent())
	m.win.SetMainMenu(m.buildMenu())
	m.win.Resize(fyne.NewSize(1280, 800))
	m.win.SetMaster()
	m.registerKeys()
	m.win.SetOnDropped(m.onDropped)
	m.win.SetCloseIntercept(m.confirmClose)

	events := c.Subscribe()
	go m.listen(events)
	go m.runLive()
	m.refresh(true)
	return m
}

// Window restituisce la finestra Fyne.
func (m *MainWindow) Window() fyne.Window { return m.win }

// quit chiude l'applicazione senza chiedere conferma.
func (m *MainWindow) quit() {
	close(m.stop)
	m.win.SetCloseIntercept(nil)
	m.win.Close()
}

// ---------------------------------------------------------------- layout

func (m *MainWindow) buildContent() fyne.CanvasObject {
	m.sidebar = newCollectionsPanel(m)
	m.cues = newCueList(m)
	m.active = newActivePanel(m)
	m.inspector = newInspectorPanel(m)
	m.transport = newTransportBar(m)

	center := container.NewVSplit(m.cues.object(), m.active.object())
	center.Offset = 0.68
	right := container.NewHSplit(center, m.inspector.object())
	right.Offset = 0.76
	main := container.NewHSplit(m.sidebar.object(), right)
	main.Offset = 0.17

	m.status = widget.NewLabel("")
	m.status.Truncation = fyne.TextTruncateEllipsis
	bottom := container.NewVBox(widget.NewSeparator(), m.transport.object(), widget.NewSeparator(), m.status)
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
		if len(cols) > 0 {
			m.colID = cols[0].ID
		}
	}
	if m.selCueID != "" {
		if q, _, _ := m.snap.Show.FindCue(m.selCueID); q == nil {
			m.selCueID = ""
		}
	}
	m.sidebar.refresh()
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

func (m *MainWindow) selectedCue() *show.Cue {
	q, _, _ := m.snap.Show.FindCue(m.selCueID)
	return q
}

func (m *MainWindow) selectCollection(id string) {
	if id == m.colID {
		return
	}
	m.colID, m.selCueID = id, ""
	m.cues.refresh()
	m.inspector.refresh()
}

func (m *MainWindow) selectCue(id string) {
	m.selCueID = id
	m.cues.refreshSelection()
	m.inspector.refresh()
}

func (m *MainWindow) updateTitle() {
	name := i18n.T("show.untitled")
	if m.snap.Path != "" {
		name = show.NameFromPath(m.snap.Path)
	}
	if m.snap.Dirty {
		name += " •"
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
			live := m.core.Live()
			slowTick := n%30 == 0
			fyne.Do(func() {
				m.live = make(map[string]core.ActiveCue, len(live))
				for _, a := range live {
					m.live[a.CueID] = a
				}
				m.transport.meter.Push(peak, now)
				m.active.update(live, now)
				m.cues.updateLive()
				if slowTick {
					m.refreshStatus()
				}
			})
		}
	}
}

// ---------------------------------------------------------------- comandi

// exec esegue un comando e mostra l'eventuale errore.
func (m *MainWindow) exec(cmd core.Command) bool {
	if err := m.core.Execute(cmd); err != nil {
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

// panic: Esc ferma tutto con dissolvenza; due volte entro un secondo, stop secco.
func (m *MainWindow) panic() {
	now := time.Now()
	if now.Sub(m.lastEsc) < panicDoubleTap {
		m.exec(core.CutAll{})
		m.lastEsc = time.Time{}
		return
	}
	m.lastEsc = now
	m.exec(core.StopAll{})
}

func (m *MainWindow) removeSelected() {
	q := m.selectedCue()
	if q == nil {
		return
	}
	id := q.ID
	do := func() {
		col := m.collection()
		next := ""
		if col != nil {
			if i := col.IndexOf(id); i >= 0 && i+1 < len(col.Cues) {
				next = col.Cues[i+1].ID
			} else if i > 0 {
				next = col.Cues[i-1].ID
			}
		}
		if m.exec(core.RemoveCues{IDs: []string{id}}) {
			m.selCueID = next
		}
	}
	if m.snap.Active[id] {
		dialog.ShowConfirm(i18n.T("confirm.remove_active.title"), i18n.T("confirm.remove_active.body", q.Name),
			func(ok bool) {
				if ok {
					do()
				}
			}, m.win)
		return
	}
	do()
}

func (m *MainWindow) moveSelected(delta int) {
	if m.selCueID != "" {
		m.exec(core.MoveCue{ID: m.selCueID, Delta: delta})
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

func (m *MainWindow) setMaster(db float64) {
	m.exec(core.SetMasterVolume{DB: db})
}

func (m *MainWindow) stepMaster(delta float64) {
	db := m.snap.Show.Settings.Outputs.Main.VolumeDB
	db = math.Max(masterMinDB, math.Min(masterMaxDB, math.Max(db, masterMinDB)+delta))
	if db <= masterMinDB {
		db = dsp.MinDB
	}
	m.setMaster(db)
}

// ---------------------------------------------------------------- stato e avvisi

func (m *MainWindow) showWarning(msg string) {
	m.warning, m.warnUntil = msg, time.Now().Add(8*time.Second)
	m.refreshStatus()
}

func (m *MainWindow) refreshStatus() {
	if m.warning != "" && time.Now().Before(m.warnUntil) {
		m.status.Importance = widget.WarningImportance
		m.status.SetText("⚠ " + m.warning)
		return
	}
	m.status.Importance = widget.MediumImportance
	name, rate, buf, ok := m.audio.Status()
	if !ok {
		m.status.SetText(i18n.T("status.no_device"))
		return
	}
	text := i18n.T("status.device", name, rate, buf)
	text += " · " + i18n.T("status.voices", len(m.live))
	if s, ok := m.audio.Stats(); ok {
		text += " · " + i18n.T("status.driver", s.Late, float64(s.MaxInterval)/float64(time.Millisecond))
	}
	m.status.SetText(text)
}

// ---------------------------------------------------------------- tastiera

func (m *MainWindow) registerKeys() {
	c := m.win.Canvas()
	c.SetOnTypedKey(func(e *fyne.KeyEvent) {
		switch e.Name {
		case fyne.KeyReturn, fyne.KeyEnter:
			m.toggleSelected()
		case fyne.KeyEscape:
			m.panic()
		case fyne.KeyS:
			m.stopSelected(false)
		case fyne.KeyDelete, fyne.KeyBackspace:
			m.removeSelected()
		case fyne.KeyUp:
			m.moveSelection(-1)
		case fyne.KeyDown:
			m.moveSelection(+1)
		}
	})
	add := func(key fyne.KeyName, mod fyne.KeyModifier, f func()) {
		c.AddShortcut(&desktop.CustomShortcut{KeyName: key, Modifier: mod}, func(fyne.Shortcut) { f() })
	}
	add(fyne.KeyS, fyne.KeyModifierShift, func() { m.stopSelected(true) })
	add(fyne.KeyUp, fyne.KeyModifierAlt, func() { m.moveSelected(-1) })
	add(fyne.KeyDown, fyne.KeyModifierAlt, func() { m.moveSelected(+1) })
	add(fyne.KeyUp, fyne.KeyModifierShortcutDefault, func() { m.stepMaster(+1) })
	add(fyne.KeyDown, fyne.KeyModifierShortcutDefault, func() { m.stepMaster(-1) })

	// Su macOS le scorciatoie dei menu le gestisce il menu nativo; altrove
	// vanno registrate anche sulla finestra.
	if runtime.GOOS != "darwin" {
		for _, menu := range m.menu.Items {
			for _, it := range menu.Items {
				if it.Shortcut != nil && it.Action != nil {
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
	case len(m.snap.Active) > 0:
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

// OpenAtStartup apre uno show passato da riga di comando.
func (m *MainWindow) OpenAtStartup(path string) { m.openPath(path) }
