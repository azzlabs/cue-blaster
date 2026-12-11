package ui

import (
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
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
		m.visualFileDialog(p.ids)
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

	s.durBox = container.NewVBox(widget.NewForm(widget.NewFormItem(i18n.T("visual.duration"), s.duration)),
		hint(i18n.T("visual.duration_hint")))

	s.details = container.NewVBox(
		s.file,
		container.NewHBox(s.replace, s.remove),
		widget.NewForm(
			widget.NewFormItem(i18n.T("visual.output"), s.output),
			widget.NewFormItem(i18n.T("visual.fit"), s.fit),
		),
		s.vAudio,
		s.durBox,
	)
	s.title = collapsibleSection(p.m, "visual", i18n.T("inspector.visual"), s.details, s.add)
	s.root = s.title.obj
	return s
}

func (s *visualSection) inputs() []fyne.Disableable {
	return []fyne.Disableable{s.add, s.replace, s.remove, s.output, s.fit, s.duration, s.vAudio}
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
	} else {
		s.add.Hide()
	}
	if len(withVisual) == 0 {
		s.title.setTitle(i18n.T("inspector.visual"))
		s.details.Hide()
		return
	}
	s.details.Show()
	videos := slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return q.Visual.Kind == show.VisualVideo })
	images := slices.ContainsFunc(withVisual, func(q *show.Cue) bool { return q.Visual.Kind == show.VisualImage })
	switch {
	case videos && images:
		s.title.setTitle(i18n.T("inspector.visual_mixed"))
	case videos:
		s.title.setTitle(i18n.T("inspector.video"))
	default:
		s.title.setTitle(i18n.T("inspector.visual"))
	}
	if videos && !images {
		bindCheck(s.vAudio, withVisual, func(q *show.Cue) bool { return q.Visual.UseVideoAudio })
		s.vAudio.Show()
	} else {
		s.vAudio.Hide()
	}

	if len(withVisual) == 1 {
		q := withVisual[0]
		s.file.SetText(q.Visual.File)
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
