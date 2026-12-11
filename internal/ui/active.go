package ui

import (
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// activePanel elenca le cue in riproduzione, da qualsiasi collezione.
type activePanel struct {
	m           *MainWindow
	box         *fyne.Container
	placeholder fyne.CanvasObject
	rows        map[string]*activeRow
	order       []string
	root        fyne.CanvasObject
}

type activeRow struct {
	obj      fyne.CanvasObject
	name     *widget.Label
	state    *widget.Label
	bar      *widget.ProgressBar
	meter    *Meter
	gr       *ReductionMeter
	grBox    fyne.CanvasObject
	pause    *widget.Button
	paused   bool
	pos, len float64
}

func newActivePanel(m *MainWindow) *activePanel {
	p := &activePanel{m: m, rows: map[string]*activeRow{}}
	p.box = container.NewVBox()
	p.placeholder = placeholder(i18n.T("active.empty"))
	p.root = container.NewBorder(sectionTitle(i18n.T("active.title")), nil, nil, nil,
		container.NewStack(p.placeholder, container.NewVScroll(p.box)))
	return p
}

func (p *activePanel) object() fyne.CanvasObject { return p.root }

func (p *activePanel) refresh() {}

func (p *activePanel) newRow(a core.ActiveCue) *activeRow {
	id := a.CueID
	r := &activeRow{}
	r.name = widget.NewLabel("")
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.state = widget.NewLabel("")
	r.state.Importance = widget.LowImportance
	r.bar = widget.NewProgressBar()
	r.bar.TextFormatter = func() string {
		if r.len <= 0 {
			return formatTime(r.pos) + "  /  ∞"
		}
		return formatTime(r.pos) + "  /  −" + formatTime(r.len-r.pos)
	}
	r.meter = NewMeter()
	r.gr = NewReductionMeter(compMeterMaxDB, 40)
	grLabel := widget.NewLabel(i18n.T("active.reduction"))
	grLabel.SizeName = theme.SizeNameCaptionText
	grLabel.Importance = widget.LowImportance
	r.grBox = container.NewHBox(grLabel, container.NewVBox(layout.NewSpacer(), r.gr, layout.NewSpacer()))
	r.pause = widget.NewButtonWithIcon("", theme.MediaPauseIcon(), func() { p.m.exec(core.PauseCue{ID: id}) })
	stop := widget.NewButtonWithIcon("", theme.MediaStopIcon(), func() { p.m.exec(core.StopCue{ID: id}) })
	cut := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { p.m.exec(core.CutCue{ID: id}) })
	r.pause.Importance, stop.Importance, cut.Importance = widget.LowImportance, widget.LowImportance, widget.LowImportance
	right := container.NewHBox(fixedWidth(120, r.state), r.pause, stop, cut, r.grBox,
		container.NewVBox(layout.NewSpacer(), r.meter, layout.NewSpacer()))
	top := container.NewBorder(nil, nil, nil, right, r.name)
	r.obj = container.NewVBox(top, r.bar, widget.NewSeparator())
	return r
}

// update allinea le righe alle cue attive e ne aggiorna avanzamento e meter.
func (p *activePanel) update(live []core.ActiveCue, now time.Time) {
	ids := make([]string, len(live))
	for i, a := range live {
		ids[i] = a.CueID
	}
	if !slices.Equal(ids, p.order) {
		p.box.RemoveAll()
		rows := map[string]*activeRow{}
		for _, a := range live {
			r := p.rows[a.CueID]
			if r == nil {
				r = p.newRow(a)
			}
			rows[a.CueID] = r
			p.box.Add(r.obj)
		}
		p.rows, p.order = rows, ids
		if len(live) == 0 {
			p.placeholder.Show()
		} else {
			p.placeholder.Hide()
		}
	}
	for _, a := range live {
		r := p.rows[a.CueID]
		r.pos, r.len = a.Position, a.Length
		r.name.SetText(a.Number + " · " + a.Name + "  (" + a.Collection + ")")
		r.state.SetText(stateLabel(a.State, a.Loop))
		if paused := a.State == engine.StatePaused; paused != r.paused {
			r.paused = paused
			if paused {
				r.pause.SetIcon(theme.MediaPlayIcon())
			} else {
				r.pause.SetIcon(theme.MediaPauseIcon())
			}
		}
		if a.Length > 0 {
			r.bar.SetValue(a.Position / a.Length)
		}
		r.meter.Push(a.Peak, now)
		if a.Compressor || a.Reduction > 0 {
			r.grBox.Show()
			r.gr.Push(a.Reduction, now)
		} else {
			r.grBox.Hide()
		}
	}
}

// compMeterMaxDB è il fondo scala del meter di riduzione del compressore.
const compMeterMaxDB = 20.0

func stateLabel(s engine.VoiceState, loop bool) string {
	switch s {
	case engine.StateFadingIn:
		return i18n.T("state.fading_in")
	case engine.StateFadingOut:
		return i18n.T("state.fading_out")
	case engine.StatePaused:
		return i18n.T("state.paused")
	}
	if loop {
		return i18n.T("state.loop")
	}
	return i18n.T("state.playing")
}
