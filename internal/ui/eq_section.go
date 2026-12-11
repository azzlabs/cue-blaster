package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// eqSection è la sezione "EQ grafico" dell'inspector (vedi
// specs/06-dinamica-livellamento.md#eq-grafico).
type eqSection struct {
	p        *inspectorPanel
	enabled  *widget.Check
	preset   *widget.Select
	presetLb []string
	more     *widget.Button
	graph    *curvePlot
	sliders  [show.EQBandCount]*widget.Slider
	values   [show.EQBandCount]*widget.Label
	relevel  *widget.Button
	remove   *widget.Button
	root     fyne.CanvasObject
}

// eqBandLabels sono le etichette delle bande.
var eqBandLabels = [show.EQBandCount]string{"31", "63", "125", "250", "500", "1k", "2k", "4k", "8k", "16k"}

func newEQSection(p *inspectorPanel) *eqSection {
	s := &eqSection{p: p}
	m := p.m
	s.enabled = widget.NewCheck(i18n.T("eq.enabled"), func(on bool) {
		if p.syncing {
			return
		}
		if p.update(p.ids, core.CueFields{EQEnabled: &on}) && on {
			p.comp.offerRelevel()
		}
		m.win.Canvas().Unfocus()
	})
	for _, pr := range core.EQPresets {
		s.presetLb = append(s.presetLb, i18n.T("eq.preset."+pr.Key))
	}
	s.preset = widget.NewSelect(s.presetLb, func(label string) {
		if p.syncing {
			return
		}
		eq := show.EQ{Enabled: true}
		if i := slices.Index(s.presetLb, label); i >= 0 {
			eq.GainsDB = core.EQPresets[i].GainsDB
		} else if sp := s.showPreset(label); sp != nil {
			eq.GainsDB = sp.EQ.GainsDB
		} else {
			return
		}
		p.update(p.ids, core.CueFields{EQ: &eq})
		m.win.Canvas().Unfocus()
	})
	s.preset.PlaceHolder = i18n.T("compressor.preset.custom")

	s.graph = newEQPlot()
	cols := make([]fyne.CanvasObject, show.EQBandCount)
	for i := range s.sliders {
		band := i
		sl := widget.NewSlider(-dsp.EQMaxDB, dsp.EQMaxDB)
		sl.Orientation = widget.Vertical
		sl.Step = 0.5
		val := widget.NewLabelWithStyle("0", fyne.TextAlignCenter, fyne.TextStyle{})
		val.SizeName = theme.SizeNameCaptionText
		sl.OnChanged = func(v float64) {
			if p.syncing {
				return
			}
			val.SetText(formatEQ(v))
			p.update(p.ids, core.CueFields{EQBand: &band, EQBandDB: &v})
		}
		sl.OnChangeEnded = func(float64) { m.win.Canvas().Unfocus() }
		freq := widget.NewLabelWithStyle(eqBandLabels[i], fyne.TextAlignCenter, fyne.TextStyle{})
		freq.SizeName = theme.SizeNameCaptionText
		freq.Importance = widget.LowImportance
		s.sliders[i], s.values[i] = sl, val
		cols[i] = container.NewBorder(val, freq, nil, nil, container.New(layout.NewGridWrapLayout(fyne.NewSize(24, 120)), sl))
	}
	bands := container.New(&eqColumnsLayout{}, cols...)

	s.relevel = widget.NewButtonWithIcon(i18n.T("compressor.relevel"), theme.ViewRefreshIcon(), func() {
		if ids := p.comp.activeIDs(); len(ids) > 0 {
			m.exec(core.LevelCues{IDs: ids})
		}
	})
	s.remove = widget.NewButtonWithIcon(i18n.T("eq.remove"), theme.ContentClearIcon(), func() {
		p.update(p.ids, core.CueFields{ClearEQ: true})
	})
	s.more = moreButton(m, s.menu)
	s.root = collapsibleSection(m, "eq", i18n.T("inspector.eq"),
		container.NewBorder(nil, nil, s.enabled, s.more, s.preset),
		s.graph,
		bands,
		container.NewGridWithColumns(2, s.relevel, s.remove),
		hint(i18n.T("eq.hint")),
	).obj
	return s
}

// eqColumnsLayout divide la larghezza in colonne uguali (una per banda).
type eqColumnsLayout struct{}

func (eqColumnsLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	w := size.Width / float32(len(objs))
	for i, o := range objs {
		o.Move(fyne.NewPos(float32(i)*w, 0))
		o.Resize(fyne.NewSize(w, size.Height))
	}
}

func (eqColumnsLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	h := float32(0)
	for _, o := range objs {
		h = max(h, o.MinSize().Height)
	}
	return fyne.NewSize(float32(len(objs))*26, h)
}

func formatEQ(v float64) string {
	switch {
	case v == 0:
		return "0"
	case v > 0:
		return fmt.Sprintf("+%g", v)
	}
	return strings.Replace(fmt.Sprintf("%g", v), "-", "−", 1)
}

func (s *eqSection) inputs() []fyne.Disableable {
	out := []fyne.Disableable{s.enabled, s.preset, s.relevel, s.remove}
	for _, sl := range s.sliders {
		out = append(out, sl)
	}
	return out
}

// showPreset restituisce il preset dello show con l'etichetta label.
func (s *eqSection) showPreset(label string) *show.EQPreset {
	name, ok := strings.CutPrefix(label, showPresetPrefix)
	if !ok {
		return nil
	}
	for _, sp := range s.p.m.snap.Show.Settings.EQPresets {
		if sp.Name == name {
			return &sp
		}
	}
	return nil
}

// first è l'EQ della prima cue selezionata che ne ha uno.
func (s *eqSection) first() *show.EQ {
	for _, q := range s.p.cues {
		if q.EQ != nil {
			return q.EQ
		}
	}
	return nil
}

func (s *eqSection) menu() []*fyne.MenuItem {
	m, p := s.p.m, s.p
	cur := s.first()
	locked := m.snap.SceneMode
	items := []*fyne.MenuItem{
		menuItem(i18n.T("preset.copy"), cur == nil, func() {
			e := *cur
			m.eqClip = &e
			m.showInfo(i18n.T("preset.copied_eq"))
		}),
		menuItem(i18n.T("preset.paste", len(p.ids)), m.eqClip == nil || locked, func() {
			e := *m.eqClip
			p.update(p.ids, core.CueFields{EQ: &e})
		}),
		fyne.NewMenuItemSeparator(),
		menuItem(i18n.T("preset.save_as"), cur == nil || locked, func() {
			e := *cur
			m.askPresetName(i18n.T("preset.save_eq_title"), func(name string) {
				m.exec(core.SaveEQPreset{Name: name, EQ: e})
			})
		}),
	}
	if sp := s.showPreset(s.preset.Selected); sp != nil {
		name := sp.Name
		items = append(items, menuItem(i18n.T("preset.remove", name), locked, func() {
			m.exec(core.RemovePreset{Name: name, EQ: true})
		}))
	}
	return items
}

func (s *eqSection) refresh(cues []*show.Cue, ids []string) {
	opts := slices.Clone(s.presetLb)
	for _, sp := range s.p.m.snap.Show.Settings.EQPresets {
		opts = append(opts, showPresetPrefix+sp.Name)
	}
	s.preset.SetOptions(opts)
	bindCheck(s.enabled, cues, func(q *show.Cue) bool { return q.EQ != nil && q.EQ.Enabled })

	gains := func(q *show.Cue) [show.EQBandCount]float64 {
		if q.EQ == nil {
			return [show.EQBandCount]float64{}
		}
		return q.EQ.GainsDB
	}
	for i, sl := range s.sliders {
		if v, same := common(cues, func(q *show.Cue) float64 { return gains(q)[i] }); same {
			sl.SetValue(v)
			s.values[i].SetText(formatEQ(v))
		} else {
			sl.SetValue(0)
			s.values[i].SetText("≠")
		}
	}
	g := gains(cues[0])
	if e := s.first(); e != nil {
		g = e.GainsDB
	}
	s.graph.setEQ(dsp.EQGains(g))

	sel := -1
	if g, same := common(cues, gains); same && slices.ContainsFunc(cues, func(q *show.Cue) bool { return q.EQ != nil }) {
		for i, pr := range core.EQPresets {
			if pr.GainsDB == g {
				sel = i
			}
		}
		for i, sp := range s.p.m.snap.Show.Settings.EQPresets {
			if sp.EQ.GainsDB == g {
				sel = len(s.presetLb) + i
			}
		}
	}
	if sel >= 0 {
		s.preset.SetSelectedIndex(sel)
	} else {
		s.preset.ClearSelected()
	}
	if s.first() != nil {
		s.remove.Show()
	} else {
		s.remove.Hide()
	}
	if len(s.p.comp.activeIDs()) > 0 {
		s.relevel.Show()
	} else {
		s.relevel.Hide()
	}
}
