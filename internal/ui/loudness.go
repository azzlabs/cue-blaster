package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Loudness e livellamento nella UI (vedi specs/06-dinamica-livellamento.md).

// Impostazioni dell'app.
const (
	PrefLoudnessAuto   = "loudness.auto"           // analisi automatica delle cue aggiunte
	PrefDefaultTarget  = "loudness.default_target" // target dei nuovi show
	targetQuickChoices = "-23,-16,-14"
)

// DefaultTarget restituisce il target proposto ai nuovi show.
func DefaultTarget(p fyne.Preferences) float64 {
	return p.FloatWithFallback(PrefDefaultTarget, core.DefaultTargetLUFS)
}

// formatSigned scrive un numero con il segno tipografico (−3,5 / +2).
func formatSigned(v float64, decimals int, plus bool) string {
	s := formatNumber(math.Abs(v), decimals)
	switch {
	case v < 0 && s != "0":
		return "−" + s
	case plus && s != "0":
		return "+" + s
	}
	return s
}

// ---------------------------------------------------------------- ambiti

type cueScope int

const (
	scopeSelection cueScope = iota
	scopeCollection
	scopeShow
)

func (m *MainWindow) scopeIDs(s cueScope) []string {
	switch s {
	case scopeSelection:
		return m.selectedIDs()
	case scopeCollection:
		if col := m.collection(); col != nil {
			return cueIDs(col.Cues)
		}
		return nil
	}
	var ids []string
	for _, col := range m.snap.Show.Collections {
		ids = append(ids, cueIDs(col.Cues)...)
	}
	return ids
}

func cueIDs(cues []*show.Cue) []string {
	ids := make([]string, len(cues))
	for i, q := range cues {
		ids[i] = q.ID
	}
	return ids
}

func (m *MainWindow) scopeLabels() []string {
	colName := ""
	if col := m.collection(); col != nil {
		colName = col.Name
	}
	return []string{
		i18n.T("loudness.scope.selection", len(m.scopeIDs(scopeSelection))),
		i18n.T("loudness.scope.collection", colName, len(m.scopeIDs(scopeCollection))),
		i18n.T("loudness.scope.show", len(m.scopeIDs(scopeShow))),
	}
}

// analyze mette in coda la misura delle cue dell'ambito (anche di quelle già
// misurate: è una richiesta esplicita).
func (m *MainWindow) analyze(s cueScope) {
	ids := m.scopeIDs(s)
	if len(ids) == 0 {
		m.showWarning(i18n.T("loudness.nothing"))
		return
	}
	m.exec(core.AnalyzeLoudness{IDs: ids, Force: true})
}

// levelDialog chiede l'ambito e livella.
func (m *MainWindow) levelDialog() {
	labels := m.scopeLabels()
	radio := widget.NewRadioGroup(labels, nil)
	start := scopeCollection
	if len(m.selectedIDs()) > 1 {
		start = scopeSelection
	}
	radio.SetSelected(labels[start])
	target := m.snap.Show.Settings.LoudnessTargetLUFS
	peak := i18n.T("loudness.level_info_peak", formatSigned(core.LevelCeilingDBTP, 0, false))
	if m.snap.Show.Settings.Outputs.Main.Limiter {
		peak = i18n.T("loudness.level_info_limiter")
	}
	info := widget.NewLabel(i18n.T("loudness.level_info", formatSigned(target, 1, false),
		formatSigned(core.MaxLevelGainDB, 0, true), peak))
	info.Wrapping = fyne.TextWrapWord
	body := container.NewVBox(radio, info)
	d := dialog.NewCustomConfirm(i18n.T("loudness.level_title"), i18n.T("loudness.level_ok"), i18n.T("dialog.cancel"), body,
		func(ok bool) {
			if !ok {
				return
			}
			for i, l := range labels {
				if l == radio.Selected {
					ids := m.scopeIDs(cueScope(i))
					if len(ids) == 0 {
						m.showWarning(i18n.T("loudness.nothing"))
						return
					}
					m.exec(core.LevelCues{IDs: ids})
				}
			}
		}, m.win)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// toggleAutoAnalyze accende o spegne l'analisi automatica (impostazione dell'app).
func (m *MainWindow) toggleAutoAnalyze() {
	on := !m.app.Preferences().BoolWithFallback(PrefLoudnessAuto, true)
	m.app.Preferences().SetBool(PrefLoudnessAuto, on)
	m.core.SetAutoAnalyze(on)
	m.refreshMenu()
}

// ---------------------------------------------------------------- impostazioni dello show

func (m *MainWindow) showSettingsDialog() {
	s := m.snap.Show.Settings
	target := widget.NewEntry()
	target.SetText(formatSigned(s.LoudnessTargetLUFS, 1, false))
	quick := container.NewHBox()
	for _, v := range strings.Split(targetQuickChoices, ",") {
		var f float64
		_, _ = fmt.Sscanf(v, "%g", &f)
		quick.Add(widget.NewButton(i18n.T("settings.target_"+strings.TrimPrefix(v, "-")), func() {
			target.SetText(formatSigned(f, 1, false))
		}))
	}
	asDefault := widget.NewCheck(i18n.T("settings.target_default"), nil)
	asDefault.SetChecked(DefaultTarget(m.app.Preferences()) == s.LoudnessTargetLUFS)
	panicFade := widget.NewEntry()
	panicFade.SetText(formatNumber(s.PanicFade, 3))
	fadeIn := widget.NewEntry()
	fadeIn.SetText(formatNumber(s.DefaultFadeIn, 3))
	fadeOut := widget.NewEntry()
	fadeOut.SetText(formatNumber(s.DefaultFadeOut, 3))
	limiter := widget.NewCheck(i18n.T("settings.limiter"), nil)
	limiter.SetChecked(s.Outputs.Main.Limiter)

	form := widget.NewForm(
		widget.NewFormItem(i18n.T("settings.target"), target),
		widget.NewFormItem("", quick),
		widget.NewFormItem("", asDefault),
		widget.NewFormItem(i18n.T("settings.panic_fade"), panicFade),
		widget.NewFormItem(i18n.T("settings.default_fade_in"), fadeIn),
		widget.NewFormItem(i18n.T("settings.default_fade_out"), fadeOut),
		widget.NewFormItem("", limiter),
		widget.NewFormItem("", hint(i18n.T("settings.limiter_hint"))),
	)
	locked := m.snap.SceneMode
	if locked {
		for _, w := range []fyne.Disableable{target, asDefault, panicFade, fadeIn, fadeOut, limiter} {
			w.Disable()
		}
	}
	d := dialog.NewCustomConfirm(i18n.T("settings.title"), i18n.T("settings.apply"), i18n.T("dialog.cancel"), form,
		func(ok bool) {
			if ok && !locked {
				m.applyShowSettings(target.Text, panicFade.Text, fadeIn.Text, fadeOut.Text, asDefault.Checked, limiter.Checked)
			}
		}, m.win)
	d.Resize(fyne.NewSize(480, d.MinSize().Height))
	d.Show()
}

func (m *MainWindow) applyShowSettings(targetText, panicText, inText, outText string, asDefault, limiter bool) {
	old := m.snap.Show.Settings
	var f core.ShowSettingsFields
	t, err := parseDB(strings.TrimSuffix(strings.TrimSpace(targetText), "LUFS"))
	if err != nil || t < core.MinTargetLUFS || t > core.MaxTargetLUFS {
		m.showWarning(i18n.T("settings.bad_target", formatSigned(core.MinTargetLUFS, 0, false), formatSigned(core.MaxTargetLUFS, 0, false)))
		return
	}
	if t != old.LoudnessTargetLUFS {
		f.LoudnessTargetLUFS = &t
	}
	for _, x := range []struct {
		text string
		cur  float64
		dst  **float64
	}{{panicText, old.PanicFade, &f.PanicFade}, {inText, old.DefaultFadeIn, &f.DefaultFadeIn}, {outText, old.DefaultFadeOut, &f.DefaultFadeOut}} {
		v, err := parseSeconds(x.text)
		if err != nil {
			m.showWarning(i18n.T("warn.bad_number", x.text))
			return
		}
		if v != x.cur {
			*x.dst = &v
		}
	}
	if limiter != old.Outputs.Main.Limiter {
		f.Limiter = &limiter
	}
	if asDefault {
		m.app.Preferences().SetFloat(PrefDefaultTarget, t)
		m.core.SetDefaults(LoadDefaults(m.app.Preferences()))
		m.refreshSettings()
	}
	if f == (core.ShowSettingsFields{}) || !m.exec(core.UpdateShowSettings{Fields: f}) || f.LoudnessTargetLUFS == nil {
		return
	}
	// Il target nuovo non cambia da solo i guadagni già applicati.
	var leveled []string
	for _, col := range m.snap.Show.Collections {
		for _, q := range col.Cues {
			if q.LevelGainDB != nil {
				leveled = append(leveled, q.ID)
			}
		}
	}
	if len(leveled) == 0 {
		return
	}
	dialog.ShowConfirm(i18n.T("settings.relevel_title"), i18n.T("settings.relevel", len(leveled), formatSigned(t, 1, false)),
		func(ok bool) {
			if ok {
				m.exec(core.LevelCues{IDs: leveled})
			}
		}, m.win)
}

// ---------------------------------------------------------------- inspector

// loudnessText descrive la misura delle cue per l'inspector.
func (m *MainWindow) loudnessText(cues []*show.Cue) string {
	if len(cues) > 1 {
		n, busy := 0, 0
		for _, q := range cues {
			if q.LoudnessMeasured() && q.Analysis.IntegratedLUFS != nil {
				n++
			}
			if m.snap.Analyzing[q.ID] {
				busy++
			}
		}
		s := i18n.T("loudness.multi_measured", n, len(cues))
		if busy > 0 {
			s += " · " + i18n.T("loudness.multi_busy", busy)
		}
		return s
	}
	q := cues[0]
	a := q.Analysis
	switch {
	case m.snap.Analyzing[q.ID]:
		return i18n.T("loudness.analyzing")
	case a == nil || a.MeasuredRange == nil:
		return i18n.T("loudness.not_measured")
	case a.IntegratedLUFS == nil:
		return i18n.T("loudness.no_value")
	}
	s := i18n.T("loudness.value", formatSigned(*a.IntegratedLUFS, 1, false))
	if a.TruePeakDBTP != nil && *a.TruePeakDBTP > show.MinVolumeDB {
		s += " · " + i18n.T("loudness.peak", formatSigned(*a.TruePeakDBTP, 1, false))
	}
	if !q.LoudnessMeasured() {
		s += " · " + i18n.T("loudness.stale")
	}
	return s
}

// levelText descrive il guadagno di livellamento.
func (m *MainWindow) levelText(cues []*show.Cue) string {
	key := func(q *show.Cue) string {
		if q.LevelGainDB == nil {
			return ""
		}
		return formatSigned(*q.LevelGainDB, 1, true)
	}
	v, same := common(cues, key)
	switch {
	case !same:
		return i18n.T("inspector.mixed")
	case v == "":
		return i18n.T("loudness.not_leveled")
	}
	// Con EQ o compressore il livellamento vale per l'elaborazione con cui è
	// stato fatto.
	if slices.ContainsFunc(cues, func(q *show.Cue) bool {
		k := q.ProcessingKey()
		return k != "" && (q.ProcessedLoudness == nil || q.ProcessedLoudness.Key != k)
	}) {
		return i18n.T("loudness.gain_stale", v)
	}
	return i18n.T("loudness.gain", v)
}
