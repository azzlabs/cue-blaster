// Package ui contiene finestre, pannelli e widget dell'applicazione.
package ui

import (
	"fmt"
	"image/color"
	"log/slog"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

const (
	masterMinDB    = -60.0 // in fondo al fader = −∞
	masterMaxDB    = 6.0
	meterFrameTime = time.Second / 30
)

// MainWindow è la finestra principale (vedi specs/05-interfaccia.md#layout).
type MainWindow struct {
	app     fyne.App
	win     fyne.Window
	audio   *Audio
	version string

	menu         *fyne.MainMenu
	deviceMenu   *fyne.Menu
	bufferMenu   *fyne.Menu
	toneItem     *fyne.MenuItem
	status       *widget.Label
	masterSlider *widget.Slider
	masterLabel  *widget.Label
	meter        *Meter
	stopMeter    chan struct{}
}

// NewMainWindow costruisce la finestra principale.
func NewMainWindow(app fyne.App, audio *Audio, version string) *MainWindow {
	m := &MainWindow{
		app:       app,
		win:       app.NewWindow(i18n.T("app.title")),
		audio:     audio,
		version:   version,
		stopMeter: make(chan struct{}),
	}
	m.win.SetContent(m.buildContent())
	m.win.SetMainMenu(m.buildMenu())
	m.win.Resize(fyne.NewSize(1280, 800))
	m.win.SetMaster()
	m.registerShortcuts()

	audio.OnDeviceLost = func(name string) {
		fyne.Do(func() { m.handleDeviceLost(name) })
	}
	m.win.SetOnClosed(func() { close(m.stopMeter) })
	go m.runMeter()
	return m
}

// StartAudio apre l'uscita audio salvata (o la predefinita) e aggiorna menu e
// barra di stato. Gli errori vengono mostrati nella barra di stato.
func (m *MainWindow) StartAudio() {
	if err := m.audio.Start(); err != nil {
		m.showAudioError(err)
	} else {
		m.refreshStatus()
	}
	m.rebuildDeviceMenu()
	m.menu.Refresh()
}

// Window restituisce la finestra Fyne.
func (m *MainWindow) Window() fyne.Window { return m.win }

// ---------------------------------------------------------------- layout

func (m *MainWindow) buildContent() fyne.CanvasObject {
	main := container.NewHSplit(m.buildSidebar(), container.NewHSplit(
		container.NewVSplit(m.buildCueList(), m.buildActivePanel()),
		m.buildInspector(),
	))
	main.Offset = 0.18
	inner := main.Trailing.(*container.Split)
	inner.Offset = 0.75
	inner.Leading.(*container.Split).Offset = 0.7

	m.status = widget.NewLabel("")
	m.status.Truncation = fyne.TextTruncateEllipsis

	bottom := container.NewVBox(
		widget.NewSeparator(),
		m.buildTransport(),
		widget.NewSeparator(),
		m.status,
	)
	return container.NewBorder(nil, bottom, nil, nil, main)
}

func sectionTitle(text string) fyne.CanvasObject {
	l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return l
}

func placeholder(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	l.Alignment = fyne.TextAlignCenter
	l.Wrapping = fyne.TextWrapWord
	return container.NewCenter(l)
}

func (m *MainWindow) buildSidebar() fyne.CanvasObject {
	add := widget.NewButtonWithIcon("", theme.ContentAddIcon(), nil)
	remove := widget.NewButtonWithIcon("", theme.ContentRemoveIcon(), nil)
	add.Disable()
	remove.Disable()
	return container.NewBorder(
		sectionTitle(i18n.T("sidebar.collections")),
		container.NewHBox(add, remove),
		nil, nil,
		placeholder(i18n.T("sidebar.no_collections")),
	)
}

func (m *MainWindow) buildCueList() fyne.CanvasObject {
	addFile := widget.NewButtonWithIcon("File", theme.FileAudioIcon(), nil)
	addFile.Disable()
	header := container.NewBorder(nil, nil, nil, addFile, sectionTitle(i18n.T("cues.no_collection")))

	cols := container.New(layout.NewGridLayoutWithColumns(6),
		colHeader(i18n.T("cues.col.number")),
		colHeader(i18n.T("cues.col.name")),
		colHeader(i18n.T("cues.col.duration")),
		colHeader(i18n.T("cues.col.volume")),
		colHeader(i18n.T("cues.col.fade_in")),
		colHeader(i18n.T("cues.col.fade_out")),
	)
	body := container.NewBorder(container.NewVBox(cols, widget.NewSeparator()), nil, nil, nil,
		placeholder(i18n.T("cues.empty")))
	return container.NewBorder(header, nil, nil, nil, body)
}

func colHeader(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func (m *MainWindow) buildActivePanel() fyne.CanvasObject {
	return container.NewBorder(sectionTitle(i18n.T("active.title")), nil, nil, nil,
		placeholder(i18n.T("active.empty")))
}

func (m *MainWindow) buildInspector() fyne.CanvasObject {
	return container.NewBorder(sectionTitle(i18n.T("inspector.title")), nil, nil, nil,
		placeholder(i18n.T("inspector.empty")))
}

func (m *MainWindow) buildTransport() fyne.CanvasObject {
	goBtn := bigButton(i18n.T("transport.go"), ColorPlaying, fyne.NewSize(150, 56))
	goBtn.button.Disable()
	next := widget.NewLabel(i18n.T("transport.next_none"))

	stopAll := widget.NewButtonWithIcon(i18n.T("transport.stop_all"), theme.MediaStopIcon(), nil)
	stopAll.Importance = widget.DangerImportance
	stopAll.Disable()

	m.masterSlider = widget.NewSlider(masterMinDB, masterMaxDB)
	m.masterSlider.Step = 0.5
	m.masterLabel = widget.NewLabel("")
	m.setMasterUI(m.audio.MasterDB())
	m.masterSlider.OnChanged = func(v float64) {
		db := v
		if v <= masterMinDB {
			db = dsp.MinDB
		}
		m.audio.SetMasterDB(db)
		m.masterLabel.SetText(formatDB(db))
	}
	m.meter = NewMeter()

	master := container.NewHBox(
		widget.NewLabelWithStyle(i18n.T("transport.master_main"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.New(layout.NewGridWrapLayout(fyne.NewSize(200, m.masterSlider.MinSize().Height)), m.masterSlider),
		container.New(layout.NewGridWrapLayout(fyne.NewSize(80, m.masterLabel.MinSize().Height)), m.masterLabel),
		container.NewVBox(layout.NewSpacer(), m.meter, layout.NewSpacer()),
	)

	left := container.NewHBox(goBtn.CanvasObject, container.NewCenter(next), container.NewCenter(stopAll))
	return container.NewBorder(nil, nil, left, master)
}

func (m *MainWindow) setMasterUI(db float64) {
	v := math.Max(masterMinDB, math.Min(masterMaxDB, db))
	m.masterSlider.Value = v
	m.masterSlider.Refresh()
	m.masterLabel.SetText(formatDB(db))
}

func formatDB(db float64) string {
	if db <= masterMinDB {
		return i18n.T("level.minus_inf")
	}
	return i18n.T("level.db", db)
}

// bigButtonWidget è un pulsante con testo grande (GO).
type bigButtonWidget struct {
	fyne.CanvasObject
	button *widget.Button
}

func bigButton(text string, col color.Color, size fyne.Size) *bigButtonWidget {
	b := widget.NewButton("", nil)
	b.Importance = widget.HighImportance
	label := canvas.NewText(text, col)
	label.TextSize = 28
	label.TextStyle = fyne.TextStyle{Bold: true}
	label.Alignment = fyne.TextAlignCenter
	obj := container.New(layout.NewGridWrapLayout(size), container.NewStack(b, container.NewCenter(label)))
	return &bigButtonWidget{CanvasObject: obj, button: b}
}

// ---------------------------------------------------------------- menu

func (m *MainWindow) buildMenu() *fyne.MainMenu {
	disabled := func(label string) *fyne.MenuItem {
		it := fyne.NewMenuItem(label, nil)
		it.Disabled = true
		return it
	}

	show := fyne.NewMenu(i18n.T("menu.show"),
		disabled(i18n.T("menu.show.new")),
		disabled(i18n.T("menu.show.open")),
		disabled(i18n.T("menu.show.save")),
		disabled(i18n.T("menu.show.save_as")),
	)
	edit := fyne.NewMenu(i18n.T("menu.edit"),
		disabled(i18n.T("menu.edit.undo")),
		disabled(i18n.T("menu.edit.redo")),
	)
	playback := fyne.NewMenu(i18n.T("menu.playback"),
		disabled(i18n.T("menu.playback.go")),
		disabled(i18n.T("menu.playback.stop_all")),
	)

	m.deviceMenu = fyne.NewMenu("")
	deviceItem := fyne.NewMenuItem(i18n.T("menu.audio.device"), nil)
	deviceItem.ChildMenu = m.deviceMenu
	m.toneItem = fyne.NewMenuItem(i18n.T("menu.audio.test_tone"), func() {
		m.audio.SetTestTone(!m.audio.TestTone())
		m.toneItem.Checked = m.audio.TestTone()
		m.menu.Refresh()
	})
	m.bufferMenu = fyne.NewMenu("")
	bufferItem := fyne.NewMenuItem(i18n.T("menu.audio.buffer"), nil)
	bufferItem.ChildMenu = m.bufferMenu
	m.rebuildBufferMenu()
	audio := fyne.NewMenu(i18n.T("menu.audio"), deviceItem, bufferItem, fyne.NewMenuItemSeparator(), m.toneItem)

	video := fyne.NewMenu(i18n.T("menu.video"), disabled(i18n.T("menu.video.outputs")))
	tools := fyne.NewMenu(i18n.T("menu.tools"), disabled(i18n.T("menu.tools.loudness")))
	help := fyne.NewMenu(i18n.T("menu.help"), fyne.NewMenuItem(i18n.T("menu.help.about"), func() {
		dialog.ShowInformation(i18n.T("app.title"), i18n.T("app.about", m.version), m.win)
	}))

	m.menu = fyne.NewMainMenu(show, edit, playback, audio, video, tools, help)
	m.rebuildDeviceMenu()
	return m.menu
}

func (m *MainWindow) rebuildDeviceMenu() {
	current := m.audio.DeviceID()
	items := []*fyne.MenuItem{}

	def := fyne.NewMenuItem(i18n.T("menu.audio.device_default"), func() { m.selectDevice("") })
	def.Checked = current == ""
	items = append(items, def, fyne.NewMenuItemSeparator())

	devs, err := m.audio.Devices()
	if err != nil {
		slog.Error("elenco dispositivi", "err", err)
	}
	for _, d := range devs {
		label := d.Name
		it := fyne.NewMenuItem(label, func() { m.selectDevice(d.ID) })
		it.Checked = current != "" && current == d.ID
		items = append(items, it)
	}
	items = append(items, fyne.NewMenuItemSeparator(), fyne.NewMenuItem(i18n.T("menu.audio.refresh"), func() {
		m.rebuildDeviceMenu()
		m.menu.Refresh()
	}))
	m.deviceMenu.Items = items
}

func (m *MainWindow) rebuildBufferMenu() {
	current := m.audio.BufferFrames()
	items := make([]*fyne.MenuItem, 0, len(BufferSizes))
	for _, n := range BufferSizes {
		it := fyne.NewMenuItem(i18n.T("menu.audio.buffer_item", n), func() {
			if err := m.audio.SetBufferFrames(n); err != nil {
				m.showAudioError(err)
			}
			m.rebuildBufferMenu()
			m.menu.Refresh()
			m.refreshStatus()
		})
		it.Checked = n == current
		items = append(items, it)
	}
	m.bufferMenu.Items = items
}

func (m *MainWindow) selectDevice(id string) {
	if err := m.audio.SelectDevice(id); err != nil {
		m.showAudioError(err)
	}
	m.rebuildDeviceMenu()
	m.menu.Refresh()
	m.refreshStatus()
}

func (m *MainWindow) handleDeviceLost(name string) {
	slog.Warn("dispositivo audio perso", "device", name)
	if err := m.audio.SelectDevice(""); err != nil {
		m.showAudioError(err)
	} else {
		m.refreshStatus()
		m.status.SetText(i18n.T("status.device_lost", name) + " — " + m.status.Text)
	}
	m.rebuildDeviceMenu()
	m.menu.Refresh()
}

func (m *MainWindow) showAudioError(err error) {
	slog.Error("audio", "err", err)
	m.status.SetText(i18n.T("status.device_error", err.Error()))
}

func (m *MainWindow) refreshStatus() {
	name, rate, buf, ok := m.audio.Status()
	if !ok {
		m.status.SetText(i18n.T("status.no_device"))
		return
	}
	text := i18n.T("status.device", name, rate, buf)
	if s, ok := m.audio.Stats(); ok {
		text += " · " + i18n.T("status.driver", s.Late, float64(s.MaxInterval)/float64(time.Millisecond))
	}
	m.status.SetText(text)
}

// ---------------------------------------------------------------- scorciatoie e meter

func (m *MainWindow) registerShortcuts() {
	step := func(delta float64) func(fyne.Shortcut) {
		return func(fyne.Shortcut) {
			db := m.audio.MasterDB()
			if db <= masterMinDB {
				db = masterMinDB
			}
			db = math.Max(masterMinDB, math.Min(masterMaxDB, db+delta))
			if db <= masterMinDB {
				db = dsp.MinDB
			}
			m.audio.SetMasterDB(db)
			m.setMasterUI(db)
		}
	}
	c := m.win.Canvas()
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyUp, Modifier: fyne.KeyModifierShortcutDefault}, step(+1))
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyDown, Modifier: fyne.KeyModifierShortcutDefault}, step(-1))
}

func (m *MainWindow) runMeter() {
	t := time.NewTicker(meterFrameTime)
	defer t.Stop()
	for n := 0; ; n++ {
		select {
		case <-m.stopMeter:
			return
		case now := <-t.C:
			peak := m.audio.TakePeak()
			status := n%30 == 0 // circa una volta al secondo
			fyne.Do(func() {
				m.meter.Push(peak, now)
				if status {
					m.refreshStatus()
				}
			})
		}
	}
}

// String per debug.
func (m *MainWindow) String() string { return fmt.Sprintf("MainWindow(%s)", m.version) }
