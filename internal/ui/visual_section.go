package ui

import (
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
	"github.com/azzlabs/cue-blaster/internal/winctl"
)

// visualSection è la sezione "Immagine" dell'inspector (vedi
// specs/08-video.md).
type visualSection struct {
	p        *inspectorPanel
	title    *collapsible
	vAudio   *widget.Check
	add      *widget.Button
	details  *fyne.Container
	file     *widget.Label
	replace  *widget.Button
	remove   *widget.Button
	output   *widget.Select
	fit      *widget.Select
	duration *fieldEntry
	durBox   *fyne.Container
	outIDs   []string
	fitVals  []string
	root     fyne.CanvasObject

	// Inquadratura e luminosità (vedi specs/08-video.md#inquadratura-e-luminosità).
	posX, posY, zoom *wheelEntry
	resetFraming     *widget.Button
	framingHint      fyne.CanvasObject
	bright           *wheelSlider
	brightEntry      *fieldEntry
	brightDrag       time.Time

	// Slideshow (vedi specs/08-video.md#slideshow-m11f).
	addSlides    *widget.Button
	slideBox     *fyne.Container
	slideDur     *fieldEntry
	slideXf      *fieldEntry
	slideLoop    *widget.Check
	slideRefresh string // ultima cue di cui si è riletta la cartella
	slideshows   bool   // la selezione è fatta solo di slideshow
}

func newVisualSection(p *inspectorPanel) *visualSection {
	s := &visualSection{p: p}
	m := p.m
	s.add = widget.NewButtonWithIcon(i18n.T("visual.add"), theme.FileImageIcon(), func() {
		m.visualFileDialog(p.ids)
	})
	s.file = widget.NewLabel("")
	s.file.Wrapping = fyne.TextWrapBreak
	s.file.SizeName = theme.SizeNameCaptionText
	s.replace = widget.NewButtonWithIcon(i18n.T("visual.replace"), theme.FileImageIcon(), func() {
		if s.slideshows {
			ids := p.ids
			m.slideshowFolderDialog(func(dir string) { p.update(ids, core.CueFields{SlideshowFolder: &dir}) })
			return
		}
		m.visualFileDialog(p.ids)
	})
	s.addSlides = widget.NewButtonWithIcon(i18n.T("visual.add_slideshow"), slideshowIcon, func() {
		ids := p.ids
		m.slideshowFolderDialog(func(dir string) { p.update(ids, core.CueFields{SlideshowFolder: &dir}) })
	})
	s.replace.Importance = widget.LowImportance
	s.remove = widget.NewButtonWithIcon(i18n.T("visual.remove"), theme.ContentClearIcon(), func() {
		p.update(p.ids, core.CueFields{ClearVisual: true})
	})
	s.remove.Importance = widget.LowImportance

	s.output = widget.NewSelect(nil, func(label string) {
		if p.syncing {
			return
		}
		if i := slices.Index(s.output.Options, label); i >= 0 && i < len(s.outIDs) {
			id := s.outIDs[i]
			p.update(p.ids, core.CueFields{VisualOutput: &id})
		}
		m.win.Canvas().Unfocus()
	})
	s.output.PlaceHolder = i18n.T("inspector.mixed")

	s.fitVals = append([]string{""}, show.Fits...)
	fitLabels := []string{i18n.T("fit.default")}
	for _, f := range show.Fits {
		fitLabels = append(fitLabels, i18n.T("fit."+f))
	}
	s.fit = widget.NewSelect(fitLabels, func(label string) {
		if p.syncing {
			return
		}
		if i := slices.Index(s.fit.Options, label); i >= 0 {
			p.update(p.ids, core.CueFields{VisualFit: &s.fitVals[i]})
		}
		m.win.Canvas().Unfocus()
	})
	s.fit.PlaceHolder = i18n.T("inspector.mixed")

	s.duration = newFieldEntry(false, func(ids []string, text string) bool {
		if strings.TrimSpace(text) == "" {
			return p.update(ids, core.CueFields{ClearImageDuration: true})
		}
		v, err := parseSeconds(text)
		if err != nil {
			m.showWarning(i18n.T("warn.bad_number", text))
			return false
		}
		return p.update(ids, core.CueFields{ImageDuration: &v})
	})
	s.duration.onEscape = m.escapeFromField
	s.vAudio = widget.NewCheck(i18n.T("visual.use_video_audio"), func(on bool) {
		if p.syncing {
			return
		}
		p.update(p.ids, core.CueFields{UseVideoAudio: &on})
	})

	commitPercent := func(set func(v float64) core.CueFields) func(ids []string, text string) bool {
		return func(ids []string, text string) bool {
			v, err := parsePercent(text)
			if err != nil {
				m.showWarning(i18n.T("warn.bad_number", text))
				return false
			}
			return p.update(ids, set(v))
		}
	}
	percent := func(set func(v float64) core.CueFields) *fieldEntry {
		e := newFieldEntry(false, commitPercent(set))
		e.onEscape = m.escapeFromField
		return e
	}
	// Posizione e zoom: 1 % per scatto di rotella, 10 % con Maiuscole.
	wheel := func(lo, hi float64, set func(v float64) core.CueFields) *wheelEntry {
		e := newWheelEntry(1, lo*100, hi*100, commitPercent(set))
		e.onEscape = m.escapeFromField
		return e
	}
	s.posX = wheel(-show.MaxOffset, show.MaxOffset, func(v float64) core.CueFields { return core.CueFields{VisualX: &v} })
	s.posY = wheel(-show.MaxOffset, show.MaxOffset, func(v float64) core.CueFields { return core.CueFields{VisualY: &v} })
	s.zoom = wheel(show.MinZoom, show.MaxZoom, func(v float64) core.CueFields { return core.CueFields{VisualZoom: &v} })
	s.resetFraming = widget.NewButtonWithIcon(i18n.T("visual.framing_reset"), theme.ViewRestoreIcon(), func() {
		p.update(p.ids, core.CueFields{ClearFraming: true})
	})
	s.resetFraming.Importance = widget.LowImportance
	s.framingHint = hint(i18n.T("visual.framing_from_output"))
	s.bright = newWheelSlider(0, 100, 1, 5)
	s.bright.OnChanged = func(v float64) {
		if p.syncing {
			return
		}
		s.brightDrag = time.Now()
		b := v / 100
		s.brightEntry.bind(p.ids, formatPercent(b), "")
		p.update(p.ids, core.CueFields{Brightness: &b})
	}
	s.bright.OnChangeEnded = func(float64) { m.win.Canvas().Unfocus() }
	s.brightEntry = percent(func(v float64) core.CueFields { return core.CueFields{Brightness: &v} })

	s.durBox = container.NewVBox(widget.NewForm(widget.NewFormItem(i18n.T("visual.duration"), s.duration)),
		hint(i18n.T("visual.duration_hint")))

	seconds := func(set func(v float64) core.CueFields) *fieldEntry {
		e := newFieldEntry(false, func(ids []string, text string) bool {
			v, err := parseSeconds(text)
			if err != nil {
				m.showWarning(i18n.T("warn.bad_number", text))
				return false
			}
			return p.update(ids, set(v))
		})
		e.onEscape = m.escapeFromField
		return e
	}
	s.slideDur = seconds(func(v float64) core.CueFields { return core.CueFields{SlideDuration: &v} })
	s.slideXf = seconds(func(v float64) core.CueFields { return core.CueFields{SlideCrossfade: &v} })
	s.slideLoop = widget.NewCheck(i18n.T("visual.slide_loop"), func(on bool) {
		if p.syncing {
			return
		}
		p.update(p.ids, core.CueFields{SlideLoop: &on})
	})
	s.slideBox = container.NewVBox(
		widget.NewForm(
			widget.NewFormItem(i18n.T("visual.slide_duration"), s.slideDur),
			widget.NewFormItem(i18n.T("visual.slide_crossfade"), s.slideXf),
		),
		s.slideLoop,
		hint(i18n.T("visual.slide_hint")),
	)
	if !winctl.Fades { // niente seconda vista: cambio via nero
		s.slideBox.Add(hint(i18n.T("visual.slide_black")))
	}

	s.details = container.NewVBox(
		s.file,
		container.NewHBox(s.replace, s.remove),
		widget.NewForm(
			widget.NewFormItem(i18n.T("visual.output"), s.output),
			widget.NewFormItem(i18n.T("visual.fit"), s.fit),
			widget.NewFormItem(i18n.T("visual.position"), framingPair(s.posX, s.posY)),
			widget.NewFormItem(i18n.T("visual.zoom"), s.zoom),
		),
		s.framingHint,
		container.NewHBox(s.resetFraming),
		widget.NewForm(widget.NewFormItem(i18n.T("visual.brightness"),
			container.NewBorder(nil, nil, nil, fixedWidth(72, s.brightEntry), s.bright))),
		s.vAudio,
		s.durBox,
		s.slideBox,
	)
	s.title = collapsibleSection(p.m, "visual", i18n.T("inspector.visual"), s.details,
		container.NewHBox(s.add, s.addSlides))
	s.root = s.title.obj
	return s
}

func (s *visualSection) inputs() []fyne.Disableable {
	return []fyne.Disableable{s.add, s.addSlides, s.replace, s.remove, s.output, s.fit, s.vAudio, s.resetFraming, s.bright,
		s.slideLoop}
}

// entries sono i campi di testo della sezione.
func (s *visualSection) entries() []*fieldEntry {
	return []*fieldEntry{s.duration, &s.posX.fieldEntry, &s.posY.fieldEntry, &s.zoom.fieldEntry, s.brightEntry,
		s.slideDur, s.slideXf}
}

func (s *visualSection) refresh(cues []*show.Cue, ids []string) {
	sh := s.p.m.snap.Show
	var withVisual []*show.Cue
	for _, q := range cues {
		if q.Visual != nil {
			withVisual = append(withVisual, q)
		}
	}
	if len(withVisual) < len(cues) {
		s.add.Show()
		s.addSlides.Show()
	} else {
		s.add.Hide()
		s.addSlides.Hide()
	}
	if len(withVisual) == 0 {
		s.title.setTitle(i18n.T("inspector.visual"))
		s.details.Hide()
		return
	}
	s.details.Show()
	videos := slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return q.Visual.Kind == show.VisualVideo })
	images := slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return q.Visual.Kind == show.VisualImage })
	slides := slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return q.IsSlideshow() })
	s.slideshows = slides && !videos && !images && len(withVisual) == len(cues)
	switch {
	case s.slideshows:
		s.title.setTitle(i18n.T("inspector.slideshow"))
	case videos && (images || slides):
		s.title.setTitle(i18n.T("inspector.visual_mixed"))
	case videos:
		s.title.setTitle(i18n.T("inspector.video"))
	default:
		s.title.setTitle(i18n.T("inspector.visual"))
	}
	if s.slideshows {
		s.replace.SetText(i18n.T("visual.replace_folder"))
		s.replace.SetIcon(theme.FolderOpenIcon())
	} else {
		s.replace.SetText(i18n.T("visual.replace"))
		s.replace.SetIcon(theme.FileImageIcon())
	}
	s.refreshSlides(withVisual, ids)
	if videos && !images {
		bindCheck(s.vAudio, withVisual, func(q *show.Cue) bool { return q.Visual.UseVideoAudio })
		s.vAudio.Show()
	} else {
		s.vAudio.Hide()
	}

	if len(withVisual) == 1 {
		q := withVisual[0]
		text := q.Visual.File
		if q.IsSlideshow() && s.p.m.snap.Status[q.ID] != core.StatusMissing {
			switch n := s.p.m.snap.Slides[q.ID]; n {
			case 0:
				text += "\n" + i18n.T("visual.slide_none")
			case 1:
				text += "\n" + i18n.T("visual.slide_count_one")
			default:
				text += "\n" + i18n.T("visual.slide_count", n)
			}
		}
		s.file.SetText(text)
		s.file.Importance = widget.MediumImportance
		if s.p.m.snap.Status[q.ID] == core.StatusMissing {
			s.file.Importance = widget.DangerImportance
		}
		s.file.Refresh()
		s.file.Show()
	} else {
		s.file.Hide()
	}
	// Togliere l'immagine si può solo se resta l'audio.
	if slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return !q.HasAudioFile() }) {
		s.remove.Hide()
	} else {
		s.remove.Show()
	}

	// Finestra di uscita.
	outs := sh.Settings.VideoOutputs
	s.outIDs = s.outIDs[:0]
	var labels []string
	for _, o := range outs {
		if o.IsMirror() {
			continue // le cue vanno sugli originali: lo specchio le ripete
		}
		s.outIDs = append(s.outIDs, o.ID)
		labels = append(labels, o.Name)
	}
	s.output.Options = labels
	if len(outs) == 0 {
		s.output.PlaceHolder = i18n.T("visual.no_outputs")
		s.output.ClearSelected()
		s.output.Disable()
	} else {
		s.output.PlaceHolder = i18n.T("inspector.mixed")
		if !s.p.locked {
			s.output.Enable()
		}
		if id, same := common(withVisual, func(q *show.Cue) string { return sh.OutputOf(q).ID }); same {
			s.output.SetSelectedIndex(slices.Index(s.outIDs, id))
		} else {
			s.output.ClearSelected()
		}
	}

	// Adattamento.
	if fit, same := common(withVisual, func(q *show.Cue) string {
		if q.Visual.Fit == nil {
			return ""
		}
		return *q.Visual.Fit
	}); same && slices.Contains(s.fitVals, fit) {
		s.fit.SetSelectedIndex(slices.Index(s.fitVals, fit))
	} else {
		s.fit.ClearSelected()
	}

	s.refreshFraming(withVisual, ids)

	// Durata: solo per le immagini senza audio.
	if slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return !q.ImageOnly() }) {
		s.durBox.Hide()
		return
	}
	s.durBox.Show()
	forever := i18n.T("visual.forever")
	d, same := common(withVisual, func(q *show.Cue) float64 {
		if q.Visual.ImageDuration == nil {
			return 0
		}
		return *q.Visual.ImageDuration
	})
	switch {
	case !same:
		s.duration.bind(ids, "", i18n.T("inspector.mixed"))
	case d == 0:
		s.duration.bind(ids, "", forever)
	default:
		s.duration.bind(ids, formatNumber(d, 3), forever)
	}
}

// refreshSlides mostra i tempi dello slideshow (solo se la selezione è fatta
// di slideshow) e, quando si seleziona uno slideshow, ne rilegge la cartella.
func (s *visualSection) refreshSlides(cues []*show.Cue, ids []string) {
	if len(cues) == 1 && cues[0].IsSlideshow() && s.slideRefresh != cues[0].ID {
		id, c := cues[0].ID, s.p.m.core
		go c.RefreshSlides(id)
	}
	s.slideRefresh = ""
	if len(cues) == 1 {
		s.slideRefresh = cues[0].ID
	}
	if !s.slideshows {
		s.slideBox.Hide()
		return
	}
	s.slideBox.Show()
	mixed := i18n.T("inspector.mixed")
	timing := func(get func(d, xf float64, loop bool) float64) (float64, bool) {
		return common(cues, func(q *show.Cue) float64 { return get(q.Visual.SlideTiming()) })
	}
	if d, same := timing(func(d, _ float64, _ bool) float64 { return d }); same {
		s.slideDur.bind(ids, formatNumber(d, 3), "")
	} else {
		s.slideDur.bind(ids, "", mixed)
	}
	if x, same := timing(func(_, xf float64, _ bool) float64 { return xf }); same {
		s.slideXf.bind(ids, formatNumber(x, 3), "")
	} else {
		s.slideXf.bind(ids, "", mixed)
	}
	bindCheck(s.slideLoop, cues, func(q *show.Cue) bool { _, _, loop := q.Visual.SlideTiming(); return loop })
}

// refreshFraming mostra inquadratura effettiva (della cue o della finestra)
// e luminosità.
func (s *visualSection) refreshFraming(cues []*show.Cue, ids []string) {
	sh := s.p.m.snap.Show
	mixed := i18n.T("inspector.mixed")
	bind := func(e *wheelEntry, placeholder string, get func(f show.Framing) float64) {
		if v, same := common(cues, func(q *show.Cue) float64 { return get(sh.FramingOf(q)) }); same {
			e.bind(ids, formatPercent(v), placeholder)
		} else {
			e.bind(ids, "", mixed)
		}
	}
	bind(s.posX, "", func(f show.Framing) float64 { return f.X })
	bind(s.posY, "", func(f show.Framing) float64 { return f.Y })
	bind(s.zoom, "", func(f show.Framing) float64 { return f.Zoom })
	if slices.ContainsFunc(cues, func(q *show.Cue) bool { return q.Visual.Framing != nil }) {
		s.resetFraming.Show()
		s.framingHint.Hide()
	} else {
		s.resetFraming.Hide()
		s.framingHint.Show()
	}
	if time.Since(s.brightDrag) > 500*time.Millisecond {
		b, same := common(cues, show.BrightnessOf)
		s.bright.SetValue(b * 100)
		if same {
			s.brightEntry.bind(ids, formatPercent(b), "")
		} else {
			s.brightEntry.bind(ids, "", mixed)
		}
	}
}

// framingPair mette affiancati i campi X e Y, con la loro lettera.
func framingPair(x, y fyne.CanvasObject) fyne.CanvasObject {
	return container.NewGridWithColumns(2,
		container.NewBorder(nil, nil, widget.NewLabel("X"), nil, x),
		container.NewBorder(nil, nil, widget.NewLabel("Y"), nil, y))
}
