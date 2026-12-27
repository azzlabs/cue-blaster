package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Finestra delle impostazioni dell'app (vedi specs/05-interfaccia.md#impostazioni).
// Ogni modifica si applica e si salva subito.

type settingsWindow struct {
	m       *MainWindow
	win     fyne.Window
	p       fyne.Preferences
	refresh []func() // da richiamare quando lo stato cambia da fuori (menu)
	keyRows []func()
	poll    []func() // da richiamare periodicamente (ingressi MIDI, monitor)
	tabs    *navTabs
}

// DevOpenSettings apre le impostazioni sulla scheda tab (sviluppo).
func (m *MainWindow) DevOpenSettings(tab int) fyne.Window {
	m.openSettings()
	m.settingsUI.tabs.SelectIndex(tab)
	return m.settingsWin
}

var uiScales = []float64{0.9, 1, 1.1, 1.25, 1.5}

// openSettings apre (o porta davanti) la finestra delle impostazioni.
func (m *MainWindow) openSettings() {
	if m.settingsWin != nil {
		m.settingsWin.Show()
		m.settingsWin.RequestFocus()
		return
	}
	s := &settingsWindow{m: m, p: m.app.Preferences(), win: m.app.NewWindow(i18n.T("prefs.title"))}
	m.settingsWin = s.win
	m.settingsUI = s
	tabs := newNavTabs(
		navTab{i18n.T("prefs.general"), theme.SettingsIcon(), s.page(s.general())},
		navTab{i18n.T("prefs.defaults"), theme.DocumentCreateIcon(), s.page(s.defaults())},
		navTab{i18n.T("prefs.audio"), theme.VolumeUpIcon(), s.page(s.audio())},
		navTab{i18n.T("prefs.appearance"), theme.ColorPaletteIcon(), s.page(s.appearance())},
		navTab{i18n.T("prefs.scene"), theme.MediaPlayIcon(), s.page(s.scene())},
		navTab{i18n.T("prefs.keys"), theme.ComputerIcon(), s.page(s.shortcuts())},
		navTab{i18n.T("prefs.external"), theme.MediaMusicIcon(), s.page(s.external())},
		navTab{i18n.T("prefs.network"), networkIcon, s.page(s.network())},
	)
	s.tabs = tabs
	s.win.SetContent(tabs.obj)
	s.win.Resize(fyne.NewSize(820, 600))
	stopPoll := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stopPoll:
				return
			case <-t.C:
				fyne.Do(func() {
					for _, f := range s.poll {
						f()
					}
				})
			}
		}
	}()
	s.win.SetCloseIntercept(func() {
		close(stopPoll)
		m.ext.router.Learn(nil)
		m.keys.setLearning(false)
		m.settingsWin, m.settingsUI = nil, nil
		s.win.Close()
	})
	s.win.Show()
}

// Schede della finestra delle impostazioni.
const (
	settingsTabGeneral = iota
	settingsTabDefaults
	settingsTabAudio
	settingsTabNetwork = 7
)

// openSettingsTab apre le impostazioni su una scheda.
func (m *MainWindow) openSettingsTab(tab int) {
	m.openSettings()
	m.settingsUI.tabs.SelectIndex(tab)
}

// refreshSettings riallinea la finestra, se aperta, allo stato corrente.
func (m *MainWindow) refreshSettings() {
	if m.settingsUI == nil {
		return
	}
	for _, f := range m.settingsUI.refresh {
		f()
	}
}

func (s *settingsWindow) page(objs ...fyne.CanvasObject) fyne.CanvasObject {
	inset := insetLayout{left: 12, top: 4, right: theme.ScrollBarSize() + 12, bottom: 16}
	return newTabPage(container.NewVScroll(container.NewThemeOverride(container.New(inset, container.NewVBox(objs...)), roomyTheme{})))
}

// tabPage è una scheda delle impostazioni che non propaga Refresh al
// contenuto. Mostrare un widget lo rinfresca (Show chiama Refresh), e
// ThemeOverride a ogni Refresh crea un nuovo ambito del tema: font da
// rileggere e testi da rimisurare in tutta la pagina, decine di millisecondi
// a click (con AppTabs, che rinfrescava tutte le schede, centinaia). I
// controlli si aggiornano da soli quando cambiano valore; il cambio di tema
// arriva comunque, perché Fyne lo applica visitando l'albero degli oggetti,
// non con Refresh.
type tabPage struct {
	widget.BaseWidget
	content fyne.CanvasObject
}

func newTabPage(content fyne.CanvasObject) *tabPage {
	p := &tabPage{content: content}
	p.ExtendBaseWidget(p)
	return p
}

func (p *tabPage) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(p.content) }

// Refresh ridisegna la scheda senza rinfrescarne il contenuto.
func (p *tabPage) Refresh() { canvas.Refresh(p) }

// ---------------------------------------------------------------- controlli

func (s *settingsWindow) check(label, key string, def bool, then func(bool)) *widget.Check {
	c := widget.NewCheck(label, nil)
	c.SetChecked(s.p.BoolWithFallback(key, def))
	c.OnChanged = func(on bool) {
		s.p.SetBool(key, on)
		if then != nil {
			then(on)
		}
	}
	return c
}

// number è un campo numerico salvato in key; vuoto = empty (se ammesso).
func (s *settingsWindow) number(key string, def, lo, hi float64, empty bool, parse func(string) (float64, error), format func(float64) string, then func()) *fieldEntry {
	cur := func() string {
		v := s.p.FloatWithFallback(key, def)
		if empty && v <= 0 {
			return ""
		}
		return format(v)
	}
	var e *fieldEntry
	e = newFieldEntry(false, func(_ []string, text string) bool {
		if empty && strings.TrimSpace(text) == "" {
			s.p.SetFloat(key, 0)
		} else {
			v, err := parse(text)
			if err != nil || v < lo || v > hi {
				s.m.showWarning(i18n.T("prefs.bad_value", format(lo), format(hi)))
				return false
			}
			s.p.SetFloat(key, v)
			e.bind([]string{key}, format(v), "")
		}
		if then != nil {
			then()
		}
		return true
	})
	placeholder := ""
	if empty {
		placeholder = i18n.T("prefs.until_stopped")
	}
	e.bind([]string{key}, cur(), placeholder)
	s.refresh = append(s.refresh, func() { e.bind([]string{key}, cur(), placeholder) })
	return e
}

func (s *settingsWindow) seconds(key string, def float64, empty bool, then func()) *fieldEntry {
	return s.number(key, def, 0, 3600, empty, parseSeconds, func(v float64) string { return formatNumber(v, 3) }, then)
}

// choice è un menu a tendina salvato in key come stringa.
func (s *settingsWindow) choice(key, def string, values, labels []string, then func()) *widget.Select {
	sel := widget.NewSelect(labels, nil)
	if i := slices.Index(values, s.p.StringWithFallback(key, def)); i >= 0 {
		sel.SetSelectedIndex(i)
	}
	sel.OnChanged = func(string) {
		if i := sel.SelectedIndex(); i >= 0 {
			s.p.SetString(key, values[i])
			if then != nil {
				then()
			}
		}
	}
	return sel
}

func formItems(items ...*widget.FormItem) *widget.Form { return widget.NewForm(items...) }

func fi(label string, o fyne.CanvasObject) *widget.FormItem { return widget.NewFormItem(label, o) }

// ---------------------------------------------------------------- Generale

func (s *settingsWindow) general() fyne.CanvasObject {
	m := s.m
	auto := s.check(i18n.T("prefs.auto_analyze"), PrefLoudnessAuto, true, func(on bool) {
		m.core.SetAutoAnalyze(on)
		m.refreshMenu()
	})
	s.refresh = append(s.refresh, func() { auto.SetChecked(s.p.BoolWithFallback(PrefLoudnessAuto, true)) })

	labels := make([]string, len(cacheLimits))
	values := make([]string, len(cacheLimits))
	for i, gb := range cacheLimits {
		labels[i], values[i] = fmt.Sprintf("%d GB", gb), fmt.Sprint(gb)
	}
	cache := widget.NewSelect(labels, nil)
	if i := slices.Index(cacheLimits, s.p.IntWithFallback(prefCacheLimitGB, 5)); i >= 0 {
		cache.SetSelectedIndex(i)
	}
	cache.OnChanged = func(string) {
		i := cache.SelectedIndex()
		if i < 0 {
			return
		}
		s.p.SetInt(prefCacheLimitGB, cacheLimits[i])
		if mc := m.core.MediaCache(); mc != nil {
			go mc.SetLimit(int64(cacheLimits[i]) << 30)
		}
	}
	return container.NewVBox(
		newSectionHeader(i18n.T("prefs.startup")).obj,
		s.check(i18n.T("prefs.reopen_last"), PrefReopenLast, false, nil),
		s.check(i18n.T("prefs.confirm_quit"), prefConfirmQuit, true, nil),
		newSectionHeader(i18n.T("prefs.loudness")).obj,
		auto,
		newSectionHeader(i18n.T("prefs.media_cache")).obj,
		formItems(fi(i18n.T("prefs.cache_limit"), cache)),
		hint(i18n.T("prefs.cache_hint")),
	)
}

// ---------------------------------------------------------------- Default

func (s *settingsWindow) defaults() fyne.CanvasObject {
	m := s.m
	apply := func() { m.core.SetDefaults(LoadDefaults(s.p)) }
	f := core.FactoryDefaults()
	target := s.number(PrefDefaultTarget, f.Show.LoudnessTargetLUFS, core.MinTargetLUFS, core.MaxTargetLUFS, false,
		parseDB, func(v float64) string { return formatSigned(v, 1, false) }, apply)
	volume := s.number(prefCueVolume, 0, cueVolMinDB, cueVolMaxDB, false,
		parseDB, func(v float64) string { return formatVolume(v) }, apply)

	curveLabels := make([]string, len(curveNames))
	for i, c := range curveNames {
		curveLabels[i] = i18n.T("curve." + c)
	}
	fitVals := append([]string{""}, show.Fits...)
	fitLabels := []string{i18n.T("fit.default")}
	outLabels := []string{}
	for _, f := range show.Fits {
		fitLabels = append(fitLabels, i18n.T("fit."+f))
		outLabels = append(outLabels, i18n.T("fit."+f))
	}

	reset := widget.NewButtonWithIcon(i18n.T("prefs.reset_defaults"), theme.ViewRefreshIcon(), nil)
	box := container.NewVBox()
	build := func() {
		box.Objects = []fyne.CanvasObject{
			newSectionHeader(i18n.T("prefs.new_shows")).obj,
			hint(i18n.T("prefs.new_shows_hint")),
			formItems(
				fi(i18n.T("settings.target"), target),
				fi(i18n.T("settings.panic_fade"), s.seconds(prefShowPanicFade, f.Show.PanicFade, false, apply)),
				fi(i18n.T("settings.default_fade_in"), s.seconds(prefShowFadeIn, f.Show.FadeIn, false, apply)),
				fi(i18n.T("settings.default_fade_out"), s.seconds(prefShowFadeOut, f.Show.FadeOut, false, apply)),
				fi("", s.check(i18n.T("settings.limiter"), prefShowLimiter, f.Show.Limiter, func(bool) { apply() })),
			),
			newSectionHeader(i18n.T("prefs.new_cues")).obj,
			formItems(
				fi(i18n.T("inspector.volume"), volume),
				fi(i18n.T("inspector.curve"), s.choice(prefCueCurve, f.Cue.FadeCurve, curveNames, curveLabels, apply)),
				fi("", s.check(i18n.T("inspector.fade_at_end"), prefCueFadeAtEnd, false, func(bool) { apply() })),
				fi("", s.check(i18n.T("inspector.loop"), prefCueLoop, false, func(bool) { apply() })),
				fi("", s.check(i18n.T("inspector.follow"), prefCueFollow, false, func(bool) { apply() })),
				fi(i18n.T("inspector.overlap"), s.seconds(prefCueOverlap, 0, false, apply)),
				fi("", s.check(i18n.T("inspector.stop_others"), prefCueStopOthers, f.Cue.StopOthers, func(bool) { apply() })),
				fi("", s.check(i18n.T("inspector.stop_on_other"), prefCueStopOnOth, f.Cue.StopOnOther, func(bool) { apply() })),
			),
			newSectionHeader(i18n.T("prefs.new_visuals")).obj,
			formItems(
				fi(i18n.T("visual.duration"), s.seconds(prefCueImageDur, 0, true, apply)),
				fi("", s.check(i18n.T("visual.use_video_audio"), prefCueVideoAudio, true, func(bool) { apply() })),
				fi(i18n.T("prefs.cue_fit"), s.choice(prefCueFit, "", fitVals, fitLabels, apply)),
				fi(i18n.T("prefs.output_fit"), s.choice(prefOutputFit, show.FitContain, show.Fits, outLabels, apply)),
			),
			container.NewHBox(reset),
		}
		box.Refresh()
	}
	reset.OnTapped = func() {
		dialog.ShowConfirm(i18n.T("prefs.reset_defaults"), i18n.T("prefs.reset_defaults_body"), func(ok bool) {
			if !ok {
				return
			}
			for _, k := range []string{PrefDefaultTarget, prefShowPanicFade, prefShowFadeIn, prefShowFadeOut, prefShowLimiter,
				prefCueVolume, prefCueCurve, prefCueFadeAtEnd, prefCueLoop, prefCueFollow, prefCueOverlap,
				prefCueStopOthers, prefCueStopOnOth,
				prefCueImageDur, prefCueVideoAudio, prefCueFit, prefOutputFit} {
				s.p.RemoveValue(k)
			}
			apply()
			build()
		}, s.win)
	}
	build()
	return box
}

// ---------------------------------------------------------------- Audio

func (s *settingsWindow) audio() fyne.CanvasObject {
	m := s.m
	device := widget.NewSelect(nil, nil)
	var ids []string
	syncing := false
	loadDevices := func() {
		syncing = true
		defer func() { syncing = false }()
		ids = []string{""}
		labels := []string{i18n.T("menu.audio.device_default")}
		for _, d := range m.devices {
			ids = append(ids, d.ID)
			labels = append(labels, d.Name)
		}
		device.SetOptions(labels)
		if i := slices.Index(ids, m.audio.DeviceID()); i >= 0 {
			device.SetSelectedIndex(i)
		} else {
			device.SetSelectedIndex(0)
		}
	}
	device.OnChanged = func(string) {
		if i := device.SelectedIndex(); !syncing && i >= 0 && ids[i] != m.audio.DeviceID() {
			m.exec(core.SetOutputDevice{ID: ids[i]})
		}
	}
	rescan := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		m.setDevices(m.scanDevices())
		loadDevices()
	})

	bufLabels := make([]string, len(core.BufferSizes))
	for i, n := range core.BufferSizes {
		bufLabels[i] = i18n.T("prefs.buffer_item", n, float64(n)/48)
	}
	buffer := widget.NewSelect(bufLabels, nil)
	tone := widget.NewCheck(i18n.T("menu.audio.test_tone"), nil)
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	sync := func() {
		syncing = true
		defer func() { syncing = false }()
		buffer.SetSelectedIndex(slices.Index(core.BufferSizes, m.audio.BufferFrames()))
		tone.SetChecked(m.audio.TestTone())
		if name, rate, buf, ok := m.audio.Status(); ok {
			status.SetText(i18n.T("status.device", name, rate, buf))
		} else {
			status.SetText(i18n.T("status.no_device"))
		}
		if i := slices.Index(ids, m.audio.DeviceID()); i >= 0 {
			device.SetSelectedIndex(i)
		}
	}
	buffer.OnChanged = func(string) {
		if i := buffer.SelectedIndex(); !syncing && i >= 0 {
			m.exec(core.SetBufferFrames{Frames: core.BufferSizes[i]})
		}
	}
	tone.OnChanged = func(on bool) {
		if !syncing {
			m.exec(core.SetTestTone{On: on})
		}
	}
	loadDevices()
	sync()
	s.refresh = append(s.refresh, sync)
	return container.NewVBox(
		newSectionHeader(i18n.T("prefs.output_main")).obj,
		formItems(
			fi(i18n.T("menu.audio.device"), container.NewBorder(nil, nil, nil, rescan, device)),
			fi(i18n.T("menu.audio.buffer"), buffer),
			fi("", tone),
		),
		hint(i18n.T("prefs.buffer_hint")),
		status,
		s.previewGroup(),
	)
}

// previewGroup è il gruppo del preascolto in cuffia nella scheda Audio (vedi
// specs/03-motore-audio.md#uscite).
func (s *settingsWindow) previewGroup() fyne.CanvasObject {
	m := s.m
	device := widget.NewSelect(nil, nil)
	var ids []string
	syncing := false
	enable := widget.NewCheck(i18n.T("prefs.preview_on"), nil)
	room := widget.NewCheck(i18n.T("prefs.preview_room"), nil)
	limiter := widget.NewCheck(i18n.T("prefs.preview_limiter"), nil)
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	selectedID := func() string {
		if i := device.SelectedIndex(); i >= 0 && i < len(ids) {
			return ids[i]
		}
		return m.prev.DeviceID()
	}
	loadDevices := func() {
		syncing = true
		defer func() { syncing = false }()
		ids = []string{""}
		labels := []string{i18n.T("menu.audio.device_default")}
		for _, d := range m.devices {
			ids = append(ids, d.ID)
			labels = append(labels, d.Name)
		}
		device.SetOptions(labels)
		if i := slices.Index(ids, m.prev.DeviceID()); i >= 0 {
			device.SetSelectedIndex(i)
		} else {
			device.SetSelectedIndex(0)
		}
	}
	sync := func() {
		syncing = true
		defer func() { syncing = false }()
		enable.SetChecked(m.prev.Enabled())
		room.SetChecked(m.prev.Room())
		limiter.SetChecked(m.snap.Show.Settings.Outputs.Preview.Limiter)
		if name, rate, ok := m.prev.Status(); ok {
			status.SetText(i18n.T("status.preview_device", name, rate))
		} else {
			status.SetText(i18n.T("status.preview_off"))
		}
	}
	apply := func() {
		if !m.exec(core.SetPreview{Enabled: enable.Checked, Device: selectedID()}) {
			enable.SetChecked(false)
		}
		sync()
	}
	enable.OnChanged = func(bool) {
		if !syncing {
			apply()
		}
	}
	device.OnChanged = func(string) {
		if !syncing && enable.Checked {
			apply()
		} else if !syncing {
			m.exec(core.SetPreview{Enabled: false, Device: selectedID()}) // ricorda la scelta
		}
	}
	room.OnChanged = func(on bool) {
		if !syncing {
			m.exec(core.SetPreviewRoom{On: on})
		}
	}
	limiter.OnChanged = func(on bool) {
		if !syncing {
			m.exec(core.UpdateShowSettings{Fields: core.ShowSettingsFields{PreviewLimiter: &on}})
		}
	}
	rescan := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		m.setDevices(m.scanDevices())
		loadDevices()
	})
	loadDevices()
	sync()
	s.refresh = append(s.refresh, sync)
	return container.NewVBox(
		newSectionHeader(i18n.T("prefs.preview")).obj,
		formItems(
			fi("", enable),
			fi(i18n.T("menu.audio.device"), container.NewBorder(nil, nil, nil, rescan, device)),
			fi("", room),
			fi("", limiter),
		),
		hint(i18n.T("prefs.preview_hint")),
		status,
	)
}

// ---------------------------------------------------------------- Aspetto

func (s *settingsWindow) appearance() fyne.CanvasObject {
	m := s.m
	modes := []string{"dark", "light", "system"}
	labels := []string{i18n.T("prefs.theme_dark"), i18n.T("prefs.theme_light"), i18n.T("prefs.theme_system")}
	radio := widget.NewRadioGroup(labels, nil)
	radio.Horizontal = true
	syncing := false
	sync := func() {
		syncing = true
		radio.SetSelected(labels[slices.Index(modes, themeMode(s.p))])
		syncing = false
	}
	radio.OnChanged = func(l string) {
		if i := slices.Index(labels, l); !syncing && i >= 0 {
			s.p.SetString(PrefThemeMode, modes[i])
			m.applyTheme()
		}
	}
	sync()
	s.refresh = append(s.refresh, sync)

	scaleLabels := make([]string, len(uiScales))
	scaleVals := make([]string, len(uiScales))
	cur := float64(uiScale(s.p))
	scale := widget.NewSelect(nil, nil)
	sel := 1
	for i, v := range uiScales {
		scaleLabels[i], scaleVals[i] = fmt.Sprintf("%d%%", int(v*100+0.5)), fmt.Sprint(v)
		if v == cur {
			sel = i
		}
	}
	scale.SetOptions(scaleLabels)
	scale.SetSelectedIndex(sel)
	scale.OnChanged = func(string) {
		if i := scale.SelectedIndex(); i >= 0 {
			s.p.SetFloat(PrefUIScale, uiScales[i])
			m.applyTheme()
		}
	}
	return container.NewVBox(
		newSectionHeader(i18n.T("prefs.theme")).obj,
		radio,
		hint(i18n.T("prefs.theme_hint")),
		newSectionHeader(i18n.T("prefs.scale")).obj,
		formItems(fi(i18n.T("prefs.scale_label"), scale)),
		hint(i18n.T("prefs.scale_hint")),
		newSectionHeader(i18n.T("prefs.language")).obj,
		formItems(fi(i18n.T("prefs.language_label"), s.languageSelect())),
		hint(i18n.T("prefs.language_hint")),
	)
}

// languageSelect sceglie la lingua: automatica (quella del sistema) o una
// delle disponibili. Vale dal prossimo avvio: i testi si leggono quando si
// costruisce l'interfaccia.
func (s *settingsWindow) languageSelect() *widget.Select {
	codes := []string{""}
	sys := i18n.Resolve("", i18n.SystemLanguage())
	sysName := sys
	labels := []string{""}
	for _, l := range i18n.Languages {
		codes = append(codes, l.Code)
		labels = append(labels, l.Name)
		if l.Code == sys {
			sysName = l.Name
		}
	}
	labels[0] = i18n.T("prefs.language_auto", sysName)
	sel := widget.NewSelect(labels, nil)
	cur := s.p.String(i18n.PrefLanguage)
	if i := slices.Index(codes, cur); i >= 0 {
		sel.SetSelectedIndex(i)
	} else {
		sel.SetSelectedIndex(0)
	}
	sel.OnChanged = func(string) {
		i := sel.SelectedIndex()
		if i < 0 || codes[i] == s.p.String(i18n.PrefLanguage) {
			return
		}
		s.p.SetString(i18n.PrefLanguage, codes[i])
		if i18n.Resolve(codes[i], i18n.SystemLanguage()) != i18n.Current() {
			dialog.ShowInformation(i18n.T("prefs.language"), i18n.T("prefs.language_restart"), s.win)
		}
	}
	return sel
}

// ---------------------------------------------------------------- In scena

func (s *settingsWindow) scene() fyne.CanvasObject {
	m := s.m
	window := s.seconds(prefDoubleWindow, defaultDouble, false, nil)
	blink := s.number(prefBlinkSeconds, defaultBlink, 0, 600, false, parseSeconds,
		func(v float64) string { return formatNumber(v, 1) }, m.loadUIPrefs)
	double := s.check(i18n.T("prefs.double_stop"), prefDoubleStop, true, func(on bool) {
		if on {
			window.Enable()
		} else {
			window.Disable()
		}
	})
	if !double.Checked {
		window.Disable()
	}
	return container.NewVBox(
		newSectionHeader(i18n.T("prefs.stop_all")).obj,
		double,
		formItems(fi(i18n.T("prefs.double_window"), window)),
		hint(i18n.T("prefs.double_hint")),
		newSectionHeader(i18n.T("prefs.remaining")).obj,
		formItems(fi(i18n.T("prefs.blink"), blink)),
		hint(i18n.T("prefs.blink_hint")),
		newSectionHeader(i18n.T("prefs.scene_startup")).obj,
		s.check(i18n.T("prefs.start_locked"), PrefStartInScene, false, nil),
	)
}

// ---------------------------------------------------------------- Scorciatoie

func (s *settingsWindow) shortcuts() fyne.CanvasObject {
	k := s.m.keys
	box := container.NewVBox(hint(i18n.T("prefs.keys_hint")))
	group := ""
	for _, a := range k.actions {
		if a.group != group {
			group = a.group
			box.Add(newSectionHeader(i18n.T("prefs.keys." + group)).obj)
		}
		name := widget.NewLabel(a.label())
		name.Truncation = fyne.TextTruncateEllipsis
		keys := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		update := func() {
			keys.SetText(bindingsText(k.cur[a.id]))
			if slices.Equal(k.cur[a.id], a.def) {
				keys.Importance = widget.MediumImportance
			} else {
				keys.Importance = widget.HighImportance
			}
			keys.Refresh()
		}
		update()
		s.keyRows = append(s.keyRows, update)
		learn := widget.NewButtonWithIcon(i18n.T("prefs.learn"), theme.MediaRecordIcon(), func() { s.learn(a) })
		clearB := widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() {
			k.set(a.id, nil)
			s.updateKeys()
		})
		resetB := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
			k.reset(a.id)
			s.updateKeys()
		})
		clearB.Importance, resetB.Importance = widget.LowImportance, widget.LowImportance
		right := container.NewHBox(fixedWidth(150, keys), learn, clearB, resetB)
		box.Add(container.NewBorder(nil, nil, nil, right, name))
	}
	all := widget.NewButtonWithIcon(i18n.T("prefs.keys_reset_all"), theme.ViewRefreshIcon(), func() {
		dialog.ShowConfirm(i18n.T("prefs.keys_reset_all"), i18n.T("prefs.keys_reset_all_body"), func(ok bool) {
			if ok {
				k.reset("")
				s.updateKeys()
			}
		}, s.win)
	})
	box.Add(layout.NewSpacer())
	box.Add(container.NewHBox(all))
	box.Add(hint(i18n.T("prefs.keys_fixed")))
	return box
}

func (s *settingsWindow) updateKeys() {
	for _, f := range s.keyRows {
		f()
	}
}

// learn aspetta la prossima combinazione e la lega all'azione a.
func (s *settingsWindow) learn(a *keyAction) {
	k := s.m.keys
	msg := widget.NewLabel(i18n.T("prefs.learn_prompt", a.label()))
	msg.Wrapping = fyne.TextWrapWord
	errLabel := widget.NewLabel("")
	errLabel.Importance = widget.DangerImportance
	errLabel.Wrapping = fyne.TextWrapWord
	catcher := newKeyCatcher()
	var d dialog.Dialog
	done := func() {
		k.setLearning(false)
		d.Hide()
	}
	catcher.onKey = func(b keyBinding) {
		if slices.Contains(reservedKeys(), b) {
			errLabel.SetText(i18n.T("prefs.learn_reserved", b.String()))
			return
		}
		if other := k.owner(b); other != nil && other != a {
			done()
			dialog.ShowConfirm(i18n.T("prefs.learn_conflict_title"),
				i18n.T("prefs.learn_conflict", b.String(), other.label(), a.label()), func(ok bool) {
					if ok {
						k.set(a.id, &b)
						s.updateKeys()
					}
				}, s.win)
			return
		}
		done()
		k.set(a.id, &b)
		s.updateKeys()
	}
	content := container.NewVBox(msg, catcher, errLabel)
	d = dialog.NewCustom(i18n.T("prefs.learn"), i18n.T("dialog.cancel"), content, s.win)
	d.SetOnClosed(func() { k.setLearning(false) })
	d.Resize(fyne.NewSize(420, 200))
	k.setLearning(true)
	d.Show()
	s.win.Canvas().Focus(catcher)
}

// keyCatcher è il riquadro che, con il focus, registra la prossima
// combinazione di tasti (anche Esc, Tab e quelle con Cmd/Ctrl/Alt). I
// modificatori si seguono a mano: KeyDown arriva prima delle scorciatoie.
type keyCatcher struct {
	widget.BaseWidget
	mods    fyne.KeyModifier
	focused bool
	text    *widget.Label
	onKey   func(keyBinding)
}

func newKeyCatcher() *keyCatcher {
	c := &keyCatcher{text: widget.NewLabelWithStyle(i18n.T("prefs.learn_waiting"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})}
	c.ExtendBaseWidget(c)
	return c
}

func (c *keyCatcher) CreateRenderer() fyne.WidgetRenderer {
	bg := widget.NewCard("", "", c.text)
	return widget.NewSimpleRenderer(bg)
}

func (c *keyCatcher) Tapped(*fyne.PointEvent) {
	if cv := fyne.CurrentApp().Driver().CanvasForObject(c); cv != nil {
		cv.Focus(c)
	}
}

func (c *keyCatcher) FocusGained()            { c.focused = true; c.mods = 0 }
func (c *keyCatcher) FocusLost()              { c.focused = false }
func (c *keyCatcher) TypedRune(rune)          {}
func (c *keyCatcher) TypedKey(*fyne.KeyEvent) {}
func (c *keyCatcher) AcceptsTab() bool        { return true }

var modifierKeys = map[fyne.KeyName]fyne.KeyModifier{
	desktop.KeyShiftLeft: fyne.KeyModifierShift, desktop.KeyShiftRight: fyne.KeyModifierShift,
	desktop.KeyControlLeft: fyne.KeyModifierControl, desktop.KeyControlRight: fyne.KeyModifierControl,
	desktop.KeyAltLeft: fyne.KeyModifierAlt, desktop.KeyAltRight: fyne.KeyModifierAlt,
	desktop.KeySuperLeft: fyne.KeyModifierSuper, desktop.KeySuperRight: fyne.KeyModifierSuper,
}

func (c *keyCatcher) KeyDown(e *fyne.KeyEvent) {
	if m, ok := modifierKeys[e.Name]; ok {
		c.mods |= m
		return
	}
	if e.Name == "" || e.Name == fyne.KeyUnknown || c.onKey == nil {
		return
	}
	c.onKey(keyBinding{Key: e.Name, Mods: c.mods})
}

func (c *keyCatcher) KeyUp(e *fyne.KeyEvent) {
	if m, ok := modifierKeys[e.Name]; ok {
		c.mods &^= m
	}
}
