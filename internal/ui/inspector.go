package ui

import (
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
	"github.com/azzlabs/cue-blaster/internal/waveform"
)

const (
	cueVolMinDB = -60.0 // in fondo al cursore = −∞
	cueVolMaxDB = 12.0
)

var curveNames = []string{"equal_power", "linear", "exponential"}

// inspectorPanel modifica le cue selezionate (vedi specs/05-interfaccia.md#inspector).
// Con più cue selezionate mostra solo i campi comuni; un campo con valori
// diversi resta vuoto.
type inspectorPanel struct {
	m    *MainWindow
	ids  []string
	cues []*show.Cue

	title       *widget.Label
	placeholder fyne.CanvasObject
	body        *fyne.Container

	// solo cue singola
	single  *fyne.Container
	name    *fieldEntry
	number  *fieldEntry
	file    *widget.Label
	info    *widget.Label
	trim    *fyne.Container
	wave    *waveView
	start   *fieldEntry
	end     *fieldEntry
	notes   *fieldEntry
	notesBx *fyne.Container

	// comuni
	volSlider *wheelSlider
	volEntry  *fieldEntry
	volDrag   time.Time
	syncing   bool
	fadeIn    *fieldEntry
	fadeOut   *fieldEntry
	curve     *widget.Select
	atEnd     *widget.Check
	loop      *widget.Check
	follow    *widget.Select
	overForm  *widget.Form
	delayForm *widget.Form
	delay     *fieldEntry
	stopOther *widget.Check // ferma le altre quando parte
	stopOnOth *widget.Check // si ferma quando ne parte un'altra
	overlap   *fieldEntry
	loudInfo  *widget.Label
	levelInfo *widget.Label
	comp      *compSection
	visual    *visualSection
	midi      *midiSection
	fades     fyne.CanvasObject // fade-in, fade-out e curva (non per le cue MIDI)
	volForm   fyne.CanvasObject
	audioOnly []fyne.CanvasObject // nascosti se nessuna cue selezionata ha audio
	removeAud *widget.Button
	swatches  []*swatch
	entries   []*fieldEntry
	inputs    []fyne.Disableable // da disattivare in modalità scena
	replace   *widget.Button
	listen    []*widget.Button
	phones    *widget.Button // avvia in cuffia (con il preascolto acceso)
	trig      *triggerSection
	eq        *eqSection
	locked    bool

	waveSrc   string
	wavePeaks waveform.Peaks
	waveOK    bool

	scroll *container.Scroll
	root   fyne.CanvasObject
}

func newInspectorPanel(m *MainWindow) *inspectorPanel {
	p := &inspectorPanel{m: m}
	p.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	p.title.Truncation = fyne.TextTruncateEllipsis
	esc := m.escapeFromField

	// --- intestazione (cue singola)
	p.name = newFieldEntry(false, func(ids []string, s string) bool {
		return p.update(ids, core.CueFields{Name: &s})
	})
	p.number = newFieldEntry(false, func(ids []string, s string) bool {
		return p.update(ids, core.CueFields{Number: &s})
	})
	p.file = widget.NewLabel("")
	p.file.Wrapping = fyne.TextWrapBreak
	p.file.SizeName = theme.SizeNameCaptionText
	replace := widget.NewButtonWithIcon(i18n.T("inspector.replace_file"), theme.FileAudioIcon(), func() {
		m.replaceFileDialog(p.ids)
	})
	replace.Importance = widget.LowImportance
	p.removeAud = widget.NewButtonWithIcon(i18n.T("inspector.remove_audio"), theme.ContentClearIcon(), func() {
		empty := ""
		p.update(p.ids, core.CueFields{AudioFile: &empty})
	})
	p.removeAud.Importance = widget.LowImportance
	p.info = widget.NewLabel("")
	p.info.Importance = widget.LowImportance
	p.info.Wrapping = fyne.TextWrapWord
	head := widget.NewForm(
		widget.NewFormItem(i18n.T("inspector.name"), p.name),
		widget.NewFormItem(i18n.T("inspector.number"), p.number),
	)
	p.single = container.NewVBox(head, p.file, p.info, container.NewHBox(replace, p.removeAud))

	// --- volume e fade (comuni)
	p.volSlider = newWheelSlider(cueVolMinDB, cueVolMaxDB, 0.5, 1)
	p.volSlider.OnChanged = func(v float64) {
		if p.syncing {
			return
		}
		p.volDrag = time.Now()
		db := v
		if v <= cueVolMinDB {
			db = show.MinVolumeDB
		}
		p.volEntry.bind(p.ids, formatVolume(db), "")
		p.update(p.ids, core.CueFields{VolumeDB: &db})
	}
	p.volSlider.OnChangeEnded = func(float64) { m.win.Canvas().Unfocus() }
	p.volEntry = newFieldEntry(false, func(ids []string, s string) bool {
		db, err := parseDB(s)
		if err != nil {
			m.showWarning(i18n.T("warn.bad_number", s))
			return false
		}
		return p.update(ids, core.CueFields{VolumeDB: &db})
	})
	p.fadeIn = p.secondsEntry(func(v float64) core.CueFields { return core.CueFields{FadeIn: &v} })
	p.fadeOut = p.secondsEntry(func(v float64) core.CueFields { return core.CueFields{FadeOut: &v} })
	labels := make([]string, len(curveNames))
	for i, c := range curveNames {
		labels[i] = i18n.T("curve." + c)
	}
	p.curve = widget.NewSelect(labels, func(s string) {
		if p.syncing {
			return
		}
		if i := slices.Index(labels, s); i >= 0 {
			p.update(p.ids, core.CueFields{FadeCurve: &curveNames[i]})
		}
		m.win.Canvas().Unfocus()
	})
	p.curve.PlaceHolder = i18n.T("inspector.mixed")
	p.atEnd = widget.NewCheck(i18n.T("inspector.fade_at_end"), func(on bool) {
		if !p.syncing {
			p.update(p.ids, core.CueFields{FadeOutAtEnd: &on})
			m.win.Canvas().Unfocus()
		}
	})
	p.loop = widget.NewCheck(i18n.T("inspector.loop"), func(on bool) {
		if !p.syncing {
			p.update(p.ids, core.CueFields{Loop: &on})
			m.win.Canvas().Unfocus()
		}
	})
	followLabels := []string{i18n.T("inspector.chain.none"), i18n.T("inspector.chain.after"), i18n.T("inspector.chain.with")}
	p.follow = widget.NewSelect(followLabels, func(s string) {
		if p.syncing {
			return
		}
		if i := slices.Index(followLabels, s); i >= 0 {
			p.update(p.ids, core.CueFields{Follow: &followModes[i]})
		}
		m.win.Canvas().Unfocus()
	})
	p.follow.PlaceHolder = i18n.T("inspector.mixed")
	p.stopOther = widget.NewCheck(i18n.T("inspector.stop_others"), func(on bool) {
		if !p.syncing {
			p.update(p.ids, core.CueFields{StopOthers: &on})
			m.win.Canvas().Unfocus()
		}
	})
	p.stopOnOth = widget.NewCheck(i18n.T("inspector.stop_on_other"), func(on bool) {
		if !p.syncing {
			p.update(p.ids, core.CueFields{StopOnOtherStart: &on})
			m.win.Canvas().Unfocus()
		}
	})
	p.overlap = p.secondsEntry(func(v float64) core.CueFields { return core.CueFields{FollowOverlap: &v} })
	p.delay = p.secondsEntry(func(v float64) core.CueFields { return core.CueFields{FollowDelay: &v} })
	p.overForm = widget.NewForm(widget.NewFormItem(i18n.T("inspector.overlap"), p.overlap))
	p.delayForm = widget.NewForm(widget.NewFormItem(i18n.T("inspector.delay"), p.delay))
	p.volForm = widget.NewForm(widget.NewFormItem(i18n.T("inspector.volume"),
		container.NewBorder(nil, nil, nil, fixedWidth(72, p.volEntry), p.volSlider)))
	common := widget.NewForm(
		widget.NewFormItem(i18n.T("inspector.fade_in"), p.fadeIn),
		widget.NewFormItem(i18n.T("inspector.fade_out"), p.fadeOut),
		widget.NewFormItem(i18n.T("inspector.curve"), p.curve),
	)
	p.fades = common
	checks := container.NewVBox(p.atEnd, p.loop,
		widget.NewForm(widget.NewFormItem(i18n.T("inspector.chain"), p.follow)),
		p.overForm, p.delayForm,
		p.stopOther, p.stopOnOth)

	// --- loudness (comune)
	p.loudInfo = widget.NewLabel("")
	p.loudInfo.Wrapping = fyne.TextWrapWord
	p.levelInfo = widget.NewLabel("")
	analyze := widget.NewButtonWithIcon(i18n.T("loudness.analyze"), theme.SearchIcon(), func() {
		m.exec(core.AnalyzeLoudness{IDs: p.ids, Force: true})
	})
	level := widget.NewButtonWithIcon(i18n.T("loudness.level"), theme.VolumeUpIcon(), func() {
		m.exec(core.LevelCues{IDs: p.ids})
	})
	clearLevel := widget.NewButtonWithIcon(i18n.T("loudness.clear"), theme.ContentClearIcon(), func() {
		p.update(p.ids, core.CueFields{ClearLevelGain: true})
	})
	loud := collapsibleSection(m, "loudness", i18n.T("inspector.loudness"),
		widget.NewForm(
			widget.NewFormItem(i18n.T("inspector.loudness_measure"), p.loudInfo),
			widget.NewFormItem(i18n.T("inspector.level_gain"), p.levelInfo),
		),
		container.NewGridWithColumns(3, analyze, level, clearLevel),
	).obj

	// --- compressore e visivo (comuni)
	p.comp = newCompSection(p)
	p.eq = newEQSection(p)
	p.visual = newVisualSection(p)
	p.midi = newMIDISection(p)

	// --- taglio rapido (cue singola)
	p.wave = newWaveView()
	p.start = p.timeEntry(false)
	p.end = p.timeEntry(true)
	p.wave.onPreview = func(end bool, t float64) {
		if end {
			p.end.bind(p.ids, formatTimeMS(t), "")
		} else {
			p.start.bind(p.ids, formatTimeMS(t), "")
		}
	}
	p.wave.onCommit = func(end bool, t float64) {
		if end {
			if d := p.duration(); d > 0 && d-t < 0.001 {
				t = 0 // fino in fondo = fine del file
			}
			p.update(p.ids, core.CueFields{End: &t})
		} else {
			p.update(p.ids, core.CueFields{Start: &t})
		}
	}
	listenStart := widget.NewButtonWithIcon(i18n.T("inspector.listen_start"), theme.MediaPlayIcon(), func() {
		p.audition(false)
	})
	listenEnd := widget.NewButtonWithIcon(i18n.T("inspector.listen_end"), theme.MediaPlayIcon(), func() {
		p.audition(true)
	})
	p.phones = widget.NewButtonWithIcon(i18n.T("inspector.preview"), headphonesIcon, func() {
		if len(p.ids) == 1 {
			m.exec(core.TogglePreviewCue{ID: p.ids[0]})
		}
	})
	p.phones.Hide()
	trimForm := widget.NewForm(
		widget.NewFormItem(i18n.T("inspector.start"), p.start),
		widget.NewFormItem(i18n.T("inspector.end"), p.end),
	)
	p.trim = collapsibleSection(m, "trim", i18n.T("inspector.trim"), p.wave, trimForm,
		container.NewGridWithColumns(2, listenStart, listenEnd),
		p.phones,
		hint(i18n.T("inspector.trim_hint")),
	).obj

	// --- colore (comune) e note (cue singola)
	swatchRow := container.NewHBox()
	for _, name := range show.CueColors {
		s := newSwatch(name, func() {
			if p.locked {
				return
			}
			n := name
			p.update(p.ids, core.CueFields{Color: &n})
		})
		p.swatches = append(p.swatches, s)
		swatchRow.Add(s)
	}
	p.notes = newFieldEntry(true, func(ids []string, s string) bool {
		return p.update(ids, core.CueFields{Notes: &s})
	})
	p.notes.SetMinRowsVisible(3)
	// Le note (solo con una cue) stanno nella stessa sezione del colore.
	notesLabel := widget.NewLabelWithStyle(i18n.T("inspector.notes"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	p.notesBx = container.NewVBox(notesLabel, p.notes)
	p.trig = newTriggerSection(m)

	p.entries = []*fieldEntry{p.name, p.number, p.volEntry, p.fadeIn, p.fadeOut, p.overlap, p.delay, p.start, p.end, p.notes}
	for _, e := range p.entries {
		e.onEscape = esc
	}
	p.entries = append(p.entries, p.comp.entries...)
	p.entries = append(p.entries, p.visual.entries()...)
	p.entries = append(p.entries, p.midi.entries()...)
	p.replace, p.listen = replace, []*widget.Button{listenStart, listenEnd}
	p.inputs = []fyne.Disableable{p.volSlider, p.curve, p.atEnd, p.loop, p.follow, p.stopOther, p.stopOnOth, replace, level, clearLevel,
		p.comp.enabled, p.comp.preset, p.comp.relevel, p.comp.remove, p.removeAud}
	p.inputs = append(p.inputs, p.visual.inputs()...)
	p.inputs = append(p.inputs, p.midi.inputs()...)
	p.inputs = append(p.inputs, p.trig.inputs()...)
	p.inputs = append(p.inputs, p.eq.inputs()...)
	for _, e := range p.entries {
		p.inputs = append(p.inputs, e)
	}

	p.audioOnly = []fyne.CanvasObject{p.volForm, p.loop, loud, p.eq.root, p.comp.root}
	p.body = container.NewVBox(
		p.single,
		p.midi.root,
		collapsibleSection(m, "playback", i18n.T("inspector.playback"), p.volForm, common, checks).obj,
		p.visual.root,
		loud,
		p.eq.root,
		p.comp.root,
		p.trim,
		p.trig.root,
		collapsibleSection(m, "color_notes", i18n.T("inspector.color_notes"), swatchRow, p.notesBx).obj,
	)
	p.placeholder = placeholder(i18n.T("inspector.empty"))
	// Margine a destra: la barra di scorrimento non copre i controlli (e il
	// marcatore di fine della forma d'onda resta afferrabile).
	inset := insetLayout{left: 4, top: 4, right: theme.ScrollBarSize() + 8, bottom: 12}
	p.scroll = container.NewVScroll(container.NewThemeOverride(container.New(inset, p.body), roomyTheme{}))
	p.root = container.NewBorder(container.NewVBox(m.inspectorHeader(), p.title), nil, nil, nil,
		container.NewStack(p.placeholder, p.scroll))
	return p
}

func hint(text string) fyne.CanvasObject {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	l.Wrapping = fyne.TextWrapWord
	l.SizeName = theme.SizeNameCaptionText
	return l
}

func (p *inspectorPanel) object() fyne.CanvasObject { return p.root }

// update applica una modifica; false se il nucleo l'ha rifiutata.
func (p *inspectorPanel) update(ids []string, f core.CueFields) bool {
	if len(ids) == 0 {
		return false
	}
	return p.m.exec(core.UpdateCues{IDs: ids, Fields: f})
}

func (p *inspectorPanel) secondsEntry(field func(v float64) core.CueFields) *fieldEntry {
	return newFieldEntry(false, func(ids []string, s string) bool {
		v, err := parseSeconds(s)
		if err != nil {
			p.m.showWarning(i18n.T("warn.bad_number", s))
			return false
		}
		return p.update(ids, field(v))
	})
}

func (p *inspectorPanel) timeEntry(end bool) *fieldEntry {
	return newFieldEntry(false, func(ids []string, s string) bool {
		v, err := parseTime(s)
		if err != nil {
			p.m.showWarning(i18n.T("warn.bad_time", s))
			return false
		}
		if end {
			return p.update(ids, core.CueFields{End: &v})
		}
		return p.update(ids, core.CueFields{Start: &v})
	})
}

func (p *inspectorPanel) duration() float64 {
	if len(p.cues) == 1 && p.cues[0].Analysis != nil {
		return p.cues[0].Analysis.Duration
	}
	return 0
}

func (p *inspectorPanel) audition(end bool) {
	if len(p.ids) == 1 {
		p.m.exec(core.AuditionCue{ID: p.ids[0], End: end})
	}
}

// ---------------------------------------------------------------- aggiornamento

func (p *inspectorPanel) refresh() {
	if p.m.panels != nil {
		defer p.m.panels.refreshInspRail() // le sezioni mostrate possono cambiare
	}
	ids := p.m.selectedIDs()
	cues := make([]*show.Cue, 0, len(ids))
	for _, id := range ids {
		if q, _, _ := p.m.snap.Show.FindCue(id); q != nil {
			cues = append(cues, q)
		}
	}
	p.ids, p.cues = ids, cues
	if len(cues) == 0 {
		p.flushEntries()
		p.title.SetText("")
		p.body.Hide()
		p.placeholder.Show()
		return
	}
	p.placeholder.Hide()
	p.body.Show()
	q := cues[0]
	multi := len(cues) > 1
	p.syncing = true
	defer func() { p.syncing = false }()

	if multi {
		p.title.SetText(i18n.T("inspector.multi", len(cues)))
		p.single.Hide()
		p.trim.Hide()
		p.notesBx.Hide()
	} else {
		p.title.SetText(q.Number + " · " + q.Name)
		p.single.Show()
		if q.HasAudioFile() || q.Kind() == show.KindVideo {
			p.trim.Show()
		} else {
			p.trim.Hide()
		}
		if q.Kind() == show.KindVideo || q.IsMIDI() { // in v1 un video non ha anche un file audio
			p.replace.Hide()
		} else {
			p.replace.Show()
		}
		if k := q.Kind(); k == show.KindImageAudio || k == show.KindSlideshowAudio {
			p.removeAud.Show()
		} else {
			p.removeAud.Hide()
		}
		if q.HasAudioFile() {
			p.replace.SetText(i18n.T("inspector.replace_file"))
		} else {
			p.replace.SetText(i18n.T("inspector.add_audio"))
		}
		p.notesBx.Show()
		p.name.bind(ids, q.Name, "")
		p.number.bind(ids, q.Number, "")
		p.notes.bind(ids, q.Notes, i18n.T("inspector.notes_placeholder"))
		file := ""
		if q.AudioFile != nil {
			file = *q.AudioFile
		}
		p.file.Importance = widget.MediumImportance
		if p.m.snap.Status[q.ID] == core.StatusMissing {
			p.file.Importance = widget.DangerImportance
		}
		p.file.SetText(file)
		if file == "" {
			p.file.Hide()
		} else {
			p.file.Show()
		}
		p.info.SetText(p.infoText(q))
		p.refreshTrim(q)
	}

	mixed := i18n.T("inspector.mixed")
	// Volume.
	vol, same := common(cues, func(q *show.Cue) float64 { return q.VolumeDB })
	if time.Since(p.volDrag) > 500*time.Millisecond {
		p.volSlider.SetValue(math.Max(cueVolMinDB, math.Min(cueVolMaxDB, vol)))
		if same {
			p.volEntry.bind(ids, formatVolume(vol), "")
		} else {
			p.volEntry.bind(ids, "", mixed)
		}
	}
	bindNumber := func(e *fieldEntry, get func(q *show.Cue) float64) {
		if v, same := common(cues, get); same {
			e.bind(ids, formatNumber(v, 3), "")
		} else {
			e.bind(ids, "", mixed)
		}
	}
	bindNumber(p.fadeIn, func(q *show.Cue) float64 { return q.FadeIn })
	bindNumber(p.fadeOut, func(q *show.Cue) float64 { return q.FadeOut })
	if c, same := common(cues, func(q *show.Cue) string { return q.FadeCurve }); same && slices.Contains(curveNames, c) {
		p.curve.SetSelectedIndex(slices.Index(curveNames, c))
	} else {
		p.curve.ClearSelected()
	}
	bindCheck(p.atEnd, cues, func(q *show.Cue) bool { return q.FadeOutAtEnd })
	bindCheck(p.loop, cues, func(q *show.Cue) bool { return q.Loop })
	p.overForm.Hide()
	p.delayForm.Hide()
	if f, same := common(cues, func(q *show.Cue) string { return q.Follow }); same && slices.Contains(followModes, f) {
		p.follow.SetSelectedIndex(slices.Index(followModes, f))
		switch f {
		case show.FollowAfter:
			p.overForm.Show()
		case show.FollowWith:
			p.delayForm.Show()
		}
	} else {
		p.follow.ClearSelected()
	}
	bindNumber(p.overlap, func(q *show.Cue) float64 { return q.FollowOverlap })
	bindNumber(p.delay, func(q *show.Cue) float64 { return q.FollowDelay })
	bindCheck(p.stopOther, cues, func(q *show.Cue) bool { return q.StopOthers })
	bindCheck(p.stopOnOth, cues, func(q *show.Cue) bool { return q.StopOnOtherStart })
	p.loudInfo.SetText(p.m.loudnessText(cues))
	p.levelInfo.SetText(p.m.levelText(cues))
	p.comp.refresh(cues, ids)
	p.eq.refresh(cues, ids)
	p.visual.refresh(cues, ids)
	p.midi.refresh(cues, ids)
	p.trig.refresh(cues, ids)
	// Le cue MIDI non hanno fade né visivo: con una cue MIDI nella selezione
	// restano solo i campi comuni.
	anyMIDI := slices.ContainsFunc(cues, func(q *show.Cue) bool { return q.IsMIDI() })
	showIf(p.fades, !anyMIDI)
	showIf(p.atEnd, !anyMIDI)
	showIf(p.visual.root, !anyMIDI)
	hasAudio := slices.ContainsFunc(cues, func(q *show.Cue) bool { return q.HasAudioTrack() })
	for _, o := range p.audioOnly {
		if hasAudio {
			o.Show()
		} else {
			o.Hide()
		}
	}
	if p.m.snap.PreviewOn && len(ids) == 1 && hasAudio {
		p.phones.Show()
	} else {
		p.phones.Hide()
	}
	p.setLocked(p.m.snap.SceneMode)
	col, same := common(cues, func(q *show.Cue) string { return q.Color })
	for _, s := range p.swatches {
		s.setSelected(same && s.name == col)
	}
}

// flushEntries applica i campi in modifica prima che spariscano.
func (p *inspectorPanel) flushEntries() {
	for _, e := range p.entries {
		e.commit()
	}
}

func (p *inspectorPanel) infoText(q *show.Cue) string {
	parts := []string{}
	if a := q.Analysis; a != nil && a.SampleRate > 0 {
		parts = append(parts, i18n.T("inspector.format_value", a.SampleRate, a.Channels))
		parts = append(parts, i18n.T("inspector.file_duration", formatTimeMS(a.Duration)))
	}
	d, ok := q.Duration()
	if q.SlideshowOnly() {
		d, ok = q.SlideshowDuration(p.m.snap.Slides[q.ID])
	}
	if ok {
		parts = append(parts, i18n.T("inspector.cue_duration", formatTimeMS(d)))
	}
	if q.Visual != nil {
		kind := i18n.T("cue_kind." + q.Kind())
		if o := p.m.snap.Show.OutputOf(q); o != nil {
			kind += " → " + o.Name
		}
		parts = append(parts, kind)
	}
	st := statusLabel(p.m.snap.Status[q.ID], p.m.snap.Active[q.ID])
	if f, ok := p.m.snap.Extracting[q.ID]; ok && !p.m.snap.Active[q.ID] {
		st = i18n.T("cue_status.extracting", int(f*100))
	}
	parts = append(parts, st)
	return strings.Join(parts, " · ")
}

func (p *inspectorPanel) refreshTrim(q *show.Cue) {
	dur := 0.0
	src := ""
	if a := q.Analysis; a != nil {
		dur, src = a.Duration, a.Waveform
	}
	if src != p.waveSrc {
		p.waveSrc = src
		p.wavePeaks, p.waveOK = waveform.Decode(src)
	}
	p.wave.set(p.wavePeaks, p.waveOK, dur, q.Start, q.EndSeconds())
	p.start.bind(p.ids, formatTimeMS(q.Start), "")
	if q.End != nil {
		p.end.bind(p.ids, formatTimeMS(*q.End), "")
	} else {
		p.end.bind(p.ids, "", i18n.T("inspector.end_of_file"))
	}
	p.updateLive()
}

// updateLive sposta la posizione di riproduzione sulla forma d'onda (~30 Hz).
func (p *inspectorPanel) updateLive() {
	if len(p.ids) != 1 {
		p.comp.graph.setDot(nil)
		return
	}
	a, ok := p.m.live[p.ids[0]]
	if ok {
		p.wave.setPlayhead(a.FilePos)
	} else {
		p.wave.setPlayhead(-1)
	}
	if !ok { // in cuffia
		a, ok = p.m.livePrev[p.ids[0]]
	}
	p.comp.updateLive(a, ok)
}

func common[T comparable](cues []*show.Cue, get func(q *show.Cue) T) (T, bool) {
	v := get(cues[0])
	for _, q := range cues[1:] {
		if get(q) != v {
			return v, false
		}
	}
	return v, true
}

// followModes sono i valori del menu della concatenazione, nell'ordine.
var followModes = []string{show.FollowNone, show.FollowAfter, show.FollowWith}

func bindCheck(c *widget.Check, cues []*show.Cue, get func(q *show.Cue) bool) {
	v, same := common(cues, get)
	if same {
		c.SetChecked(v)
	} else {
		c.Partial = true
		c.Refresh()
	}
}

// ---------------------------------------------------------------- colori

// swatch è un quadratino di colore cliccabile.
type swatch struct {
	widget.BaseWidget
	name     string
	selected bool
	onTap    func()
	rect     *canvas.Rectangle
}

func newSwatch(name string, onTap func()) *swatch {
	s := &swatch{name: name, onTap: onTap}
	fill := color.Color(color.Transparent)
	if c, ok := cueColors[name]; ok {
		fill = c
	}
	s.rect = canvas.NewRectangle(fill)
	s.rect.CornerRadius = 4
	s.rect.StrokeColor = theme.Color(theme.ColorNameDisabled)
	s.rect.StrokeWidth = 1
	s.ExtendBaseWidget(s)
	return s
}

func (s *swatch) setSelected(on bool) {
	if on == s.selected {
		return
	}
	s.selected = on
	if on {
		s.rect.StrokeColor, s.rect.StrokeWidth = theme.Color(theme.ColorNameForeground), 3
	} else {
		s.rect.StrokeColor, s.rect.StrokeWidth = theme.Color(theme.ColorNameDisabled), 1
	}
	s.rect.Refresh()
}

func (s *swatch) Tapped(*fyne.PointEvent) {
	if s.onTap != nil {
		s.onTap()
	}
}

func (s *swatch) MinSize() fyne.Size { return fyne.NewSize(26, 26) }

func (s *swatch) CreateRenderer() fyne.WidgetRenderer {
	cross := layout.NewSpacer()
	if s.name == "" { // "nessun colore": una barra diagonale
		l := canvas.NewLine(theme.Color(theme.ColorNameDisabled))
		l.StrokeWidth = 2
		l.Position1, l.Position2 = fyne.NewPos(5, 21), fyne.NewPos(21, 5)
		cross = container.NewWithoutLayout(l)
	}
	return widget.NewSimpleRenderer(container.NewStack(s.rect, cross))
}

// ---------------------------------------------------------------- stato

func statusLabel(s core.CueStatus, active bool) string {
	if active {
		return i18n.T("cue_status.playing")
	}
	switch s {
	case core.StatusReady:
		return i18n.T("cue_status.ready")
	case core.StatusPreparing:
		return i18n.T("cue_status.preparing")
	case core.StatusMissing:
		return i18n.T("cue_status.missing")
	case core.StatusError:
		return i18n.T("cue_status.error")
	case core.StatusExtracting:
		return i18n.T("cue_status.extracting", 0)
	case core.StatusUnavailable:
		return i18n.T("cue_status.video_unavailable")
	}
	return "—"
}

// setLocked disattiva i campi in modalità scena (l'ascolto resta).
func (p *inspectorPanel) setLocked(on bool) {
	if on == p.locked {
		return
	}
	p.locked = on
	for _, w := range p.inputs {
		if on {
			w.Disable()
		} else {
			w.Enable()
		}
	}
	p.wave.locked = on
}
