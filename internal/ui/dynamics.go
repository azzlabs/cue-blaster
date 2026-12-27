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
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Compressore e limiter nella UI (vedi specs/06-dinamica-livellamento.md).

// ---------------------------------------------------------------- meter di riduzione

const grDecayDBs = 20.0 // ritorno dell'indicatore, dB al secondo

// ColorReduction è il colore della riduzione di guadagno.
var ColorReduction = color.NRGBA{R: 0xf9, G: 0x73, B: 0x16, A: 0xff} // arancio

// ReductionMeter mostra una riduzione di guadagno (dB) come barra che cresce
// da destra verso sinistra, fino a maxDB. Va aggiornato con Push dal thread
// della UI.
type ReductionMeter struct {
	widget.BaseWidget
	maxDB   float64
	width   float32
	levelDB float64
	last    time.Time
}

// NewReductionMeter crea un meter di riduzione con fondo scala maxDB.
func NewReductionMeter(maxDB float64, width float32) *ReductionMeter {
	m := &ReductionMeter{maxDB: maxDB, width: width}
	m.ExtendBaseWidget(m)
	return m
}

// Push aggiunge una lettura (dB di riduzione, ≥ 0).
func (m *ReductionMeter) Push(db float64, now time.Time) {
	if !m.last.IsZero() {
		db = max(db, m.levelDB-grDecayDBs*now.Sub(m.last).Seconds())
	}
	m.levelDB, m.last = max(db, 0), now
	m.Refresh()
}

// CreateRenderer implementa fyne.Widget.
func (m *ReductionMeter) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	bar := canvas.NewRectangle(ColorReduction)
	return &reductionRenderer{m: m, bg: bg, bar: bar}
}

type reductionRenderer struct {
	m       *ReductionMeter
	bg, bar *canvas.Rectangle
}

func (r *reductionRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	w := size.Width * float32(min(r.m.levelDB/r.m.maxDB, 1))
	r.bar.Move(fyne.NewPos(size.Width-w, 0))
	r.bar.Resize(fyne.NewSize(w, size.Height))
}

func (r *reductionRenderer) MinSize() fyne.Size { return fyne.NewSize(r.m.width, meterMinHeight) }

func (r *reductionRenderer) Refresh() {
	r.bg.FillColor = theme.Color(theme.ColorNameInputBackground)
	r.Layout(r.m.Size())
	canvas.Refresh(r.m)
}

func (r *reductionRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.bg, r.bar} }
func (r *reductionRenderer) Destroy()                     {}

// ---------------------------------------------------------------- limiter master

// Avviso del limiter: più di 3 dB per più di 1 s.
const (
	limiterWarnDB   = 3.0
	limiterWarnTime = time.Second
	limiterWarnHold = 2 * time.Second // l'avviso resta acceso ancora un po'
	limiterMaxDB    = 12.0
)

// limiterIndicator è l'indicatore del limiter accanto al meter master.
type limiterIndicator struct {
	label    *widget.Label
	meter    *ReductionMeter
	over     time.Time // da quando la riduzione supera la soglia (zero = sotto)
	warnTill time.Time
	on       bool
	root     fyne.CanvasObject
}

func newLimiterIndicator() *limiterIndicator {
	l := &limiterIndicator{on: true}
	l.label = widget.NewLabel(i18n.T("limiter.label"))
	l.label.SizeName = theme.SizeNameCaptionText
	l.meter = NewReductionMeter(limiterMaxDB, 48)
	l.root = container.NewHBox(
		container.NewVBox(layout.NewSpacer(), l.label, layout.NewSpacer()),
		container.NewVBox(layout.NewSpacer(), l.meter, layout.NewSpacer()))
	return l
}

// update riceve la riduzione dell'ultimo intervallo (thread della UI).
func (l *limiterIndicator) update(on bool, db float64, now time.Time) {
	l.on = on
	if !on {
		db = 0
	}
	l.meter.Push(db, now)
	switch {
	case db <= limiterWarnDB:
		l.over = time.Time{}
	case l.over.IsZero():
		l.over = now
	case now.Sub(l.over) >= limiterWarnTime:
		l.warnTill = now.Add(limiterWarnHold)
	}
	text, imp := i18n.T("limiter.label"), widget.MediumImportance
	switch {
	case !on:
		text, imp = i18n.T("limiter.off"), widget.LowImportance
	case now.Before(l.warnTill):
		text, imp = i18n.T("limiter.warning"), widget.WarningImportance
	}
	if l.label.Text != text || l.label.Importance != imp {
		l.label.Text, l.label.Importance = text, imp
		l.label.Refresh()
	}
}

// ---------------------------------------------------------------- inspector

// compSection è la sezione "Compressore" dell'inspector.
type compSection struct {
	p        *inspectorPanel
	enabled  *widget.Check
	preset   *widget.Select
	params   *fyne.Container
	entries  []*fieldEntry
	fields   []compField
	relevel  *widget.Button
	remove   *widget.Button
	presetLb []string // preset fissi
	options  []string // preset fissi + preset dello show
	more     *widget.Button
	graph    *curvePlot
	root     fyne.CanvasObject
}

type compField struct {
	entry    *fieldEntry
	get      func(c *show.Compressor) float64
	set      func(v float64) core.CueFields
	decimals int
}

func newCompSection(p *inspectorPanel) *compSection {
	s := &compSection{p: p}
	m := p.m
	s.enabled = widget.NewCheck(i18n.T("compressor.enabled"), func(on bool) {
		if p.syncing {
			return
		}
		if p.update(p.ids, core.CueFields{CompEnabled: &on}) && on {
			s.offerRelevel()
		}
		m.win.Canvas().Unfocus()
	})

	for _, pr := range core.CompressorPresets {
		s.presetLb = append(s.presetLb, i18n.T("compressor.preset."+pr.Key))
	}
	s.preset = widget.NewSelect(s.presetLb, func(label string) {
		if p.syncing {
			return
		}
		hadActive := slices.ContainsFunc(p.cues, func(q *show.Cue) bool { return q.Compressor != nil && q.Compressor.Enabled })
		var f core.CueFields
		if i := slices.Index(s.presetLb, label); i >= 0 {
			f = core.CompressorPresets[i].Fields()
			on := true
			f.CompEnabled = &on // scegliere un preset accende il compressore
		} else if sp := s.showPreset(label); sp != nil {
			c := sp.Compressor
			c.Enabled = true
			f.Compressor = &c
		} else {
			return
		}
		if p.update(p.ids, f) && !hadActive {
			s.offerRelevel()
		}
		m.win.Canvas().Unfocus()
	})
	s.preset.PlaceHolder = i18n.T("compressor.preset.custom")

	// Campi con la rotella: step per scatto (×10 con Maiuscole) entro i
	// limiti del compressore (vedi dsp.CompParams).
	add := func(label string, decimals int, step, lo, hi float64, get func(c *show.Compressor) float64, set func(v float64) core.CueFields) *widget.FormItem {
		e := newWheelEntry(step, lo, hi, func(ids []string, text string) bool {
			v, err := parseDB(text)
			if err != nil {
				m.showWarning(i18n.T("warn.bad_number", text))
				return false
			}
			return p.update(ids, set(v))
		})
		e.decimals = decimals
		e.onEscape = m.escapeFromField
		s.fields = append(s.fields, compField{entry: &e.fieldEntry, get: get, set: set, decimals: decimals})
		s.entries = append(s.entries, &e.fieldEntry)
		return widget.NewFormItem(label, e)
	}
	form := widget.NewForm(
		add(i18n.T("compressor.threshold"), 1, 1, -60, 0, func(c *show.Compressor) float64 { return c.ThresholdDB },
			func(v float64) core.CueFields { return core.CueFields{CompThresholdDB: &v} }),
		add(i18n.T("compressor.ratio"), 1, 0.5, 1, dsp.MaxRatio, func(c *show.Compressor) float64 { return c.Ratio },
			func(v float64) core.CueFields { return core.CueFields{CompRatio: &v} }),
		add(i18n.T("compressor.attack"), 1, 1, 0.1, 200, func(c *show.Compressor) float64 { return c.AttackMS },
			func(v float64) core.CueFields { return core.CueFields{CompAttackMS: &v} }),
		add(i18n.T("compressor.release"), 0, 10, 10, 2000, func(c *show.Compressor) float64 { return c.ReleaseMS },
			func(v float64) core.CueFields { return core.CueFields{CompReleaseMS: &v} }),
		add(i18n.T("compressor.knee"), 1, 1, 0, 24, func(c *show.Compressor) float64 { return c.KneeDB },
			func(v float64) core.CueFields { return core.CueFields{CompKneeDB: &v} }),
		add(i18n.T("compressor.makeup"), 1, 0.5, 0, 24, func(c *show.Compressor) float64 { return c.MakeupDB },
			func(v float64) core.CueFields { return core.CueFields{CompMakeupDB: &v} }),
	)
	s.relevel = widget.NewButtonWithIcon(i18n.T("compressor.relevel"), theme.ViewRefreshIcon(), func() {
		if ids := s.activeIDs(); len(ids) > 0 {
			m.exec(core.LevelCues{IDs: ids})
		}
	})
	s.remove = widget.NewButtonWithIcon(i18n.T("compressor.remove"), theme.ContentClearIcon(), func() {
		p.update(p.ids, core.CueFields{ClearCompressor: true})
	})
	s.graph = newCompPlot()
	s.params = container.NewVBox(form, s.graph, container.NewGridWithColumns(2, s.relevel, s.remove),
		hint(i18n.T("compressor.hint")))
	s.more = moreButton(m, s.menu)
	s.root = collapsibleSection(m, "compressor", i18n.T("inspector.compressor"),
		container.NewBorder(nil, nil, s.enabled, s.more, s.preset),
		s.params,
	).obj
	return s
}

// showPreset restituisce il preset dello show con l'etichetta label.
func (s *compSection) showPreset(label string) *show.CompPreset {
	name, ok := strings.CutPrefix(label, showPresetPrefix)
	if !ok {
		return nil
	}
	for _, sp := range s.p.m.snap.Show.Settings.CompPresets {
		if sp.Name == name {
			return &sp
		}
	}
	return nil
}

// first è il compressore della prima cue selezionata che ne ha uno.
func (s *compSection) first() *show.Compressor {
	for _, q := range s.p.cues {
		if q.Compressor != nil {
			return q.Compressor
		}
	}
	return nil
}

// menu è il menu "⋯": copia, incolla, salva come preset, elimina preset.
func (s *compSection) menu() []*fyne.MenuItem {
	m, p := s.p.m, s.p
	cur := s.first()
	locked := m.snap.SceneMode
	items := []*fyne.MenuItem{
		menuItem(i18n.T("preset.copy"), cur == nil, func() {
			c := *cur
			m.compClip = &c
			m.showInfo(i18n.T("preset.copied_comp"))
		}),
		menuItem(i18n.T("preset.paste", len(p.ids)), m.compClip == nil || locked, func() {
			c := *m.compClip
			if p.update(p.ids, core.CueFields{Compressor: &c}) && c.Enabled {
				s.offerRelevel()
			}
		}),
		fyne.NewMenuItemSeparator(),
		menuItem(i18n.T("preset.save_as"), cur == nil || locked, func() {
			c := *cur
			m.askPresetName(i18n.T("preset.save_comp_title"), func(name string) {
				m.exec(core.SaveCompressorPreset{Name: name, Compressor: c})
			})
		}),
	}
	if sp := s.showPreset(s.preset.Selected); sp != nil {
		name := sp.Name
		items = append(items, menuItem(i18n.T("preset.remove", name), locked, func() {
			m.exec(core.RemovePreset{Name: name})
		}))
	}
	return items
}

// updateLive muove il punto dal vivo sul grafico: livello in ingresso
// (stimato da uscita, makeup e riduzione) e livello in uscita.
func (s *compSection) updateLive(a core.ActiveCue, ok bool) {
	c := s.first()
	if !ok || c == nil || !c.Enabled || len(s.p.ids) != 1 || a.Peak <= 0 {
		s.graph.setDot(nil)
		return
	}
	out := 20 * math.Log10(a.Peak)
	in := out - c.MakeupDB + a.Reduction
	if in < -60 {
		s.graph.setDot(nil)
		return
	}
	d := [2]float64{in, out}
	s.graph.setDot(&d)
}

// activeIDs sono le cue selezionate con il compressore acceso.
func (s *compSection) activeIDs() []string {
	var ids []string
	for _, q := range s.p.cues {
		if q.ProcessingKey() != "" { // compressore o EQ attivi
			ids = append(ids, q.ID)
		}
	}
	return ids
}

// offerRelevel propone di rilivellare attraverso il compressore le cue già
// livellate a cui è stato appena acceso.
func (s *compSection) offerRelevel() {
	var ids []string
	for _, id := range s.activeIDs() {
		if q, _, _ := s.p.m.snap.Show.FindCue(id); q != nil && q.LevelGainDB != nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	dialog.ShowConfirm(i18n.T("compressor.relevel_title"), i18n.T("compressor.relevel_question", len(ids)),
		func(ok bool) {
			if ok {
				s.p.m.exec(core.LevelCues{IDs: ids})
			}
		}, s.p.m.win)
}

func (s *compSection) refresh(cues []*show.Cue, ids []string) {
	mixed := i18n.T("inspector.mixed")
	s.options = slices.Clone(s.presetLb)
	for _, sp := range s.p.m.snap.Show.Settings.CompPresets {
		s.options = append(s.options, showPresetPrefix+sp.Name)
	}
	s.preset.SetOptions(s.options)
	bindCheck(s.enabled, cues, func(q *show.Cue) bool { return q.Compressor != nil && q.Compressor.Enabled })

	var withComp []*show.Cue
	for _, q := range cues {
		if q.Compressor != nil {
			withComp = append(withComp, q)
		}
	}
	if len(withComp) == 0 {
		s.params.Hide()
		s.preset.ClearSelected()
		return
	}
	s.params.Show()
	for _, f := range s.fields {
		if v, same := common(withComp, func(q *show.Cue) float64 { return f.get(q.Compressor) }); same {
			f.entry.bind(ids, formatNumber(v, f.decimals), "")
		} else {
			f.entry.bind(ids, "", mixed)
		}
	}
	sel := -1
	for i, pr := range core.CompressorPresets {
		if !slices.ContainsFunc(withComp, func(q *show.Cue) bool { return !pr.Matches(q.Compressor) }) {
			sel = i
		}
	}
	for i, sp := range s.p.m.snap.Show.Settings.CompPresets {
		if !slices.ContainsFunc(withComp, func(q *show.Cue) bool { return !sameComp(*q.Compressor, sp.Compressor) }) {
			sel = len(s.presetLb) + i
		}
	}
	if sel >= 0 {
		s.preset.SetSelectedIndex(sel)
	} else {
		s.preset.ClearSelected()
	}
	if len(s.activeIDs()) > 0 {
		s.relevel.Show()
	} else {
		s.relevel.Hide()
	}
	s.graph.setComp(compParamsOf(*withComp[0].Compressor))
}

// sameComp confronta due compressori ignorando acceso/spento.
func sameComp(a, b show.Compressor) bool {
	a.Enabled, b.Enabled = false, false
	return a == b
}

func compParamsOf(c show.Compressor) dsp.CompParams {
	return dsp.CompParams{ThresholdDB: c.ThresholdDB, Ratio: c.Ratio, AttackMS: c.AttackMS,
		ReleaseMS: c.ReleaseMS, KneeDB: c.KneeDB, MakeupDB: c.MakeupDB}
}
