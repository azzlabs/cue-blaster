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
	obj    fyne.CanvasObject
	name   *widget.Label
	state  *widget.Label
	bar    *scrubBar
	meter  *Meter
	gr     *ReductionMeter
	grBox  fyne.CanvasObject
	pause  *widget.Button
	paused bool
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

// rowKey distingue la voce in sala e quella in cuffia della stessa cue (e
// uno slideshow con i pulsanti a mano da uno senza, es. cartella mancante).
func rowKey(a core.ActiveCue) string {
	switch {
	case a.Preview:
		return a.CueID + "|cuffia"
	case a.Slideshow:
		return a.CueID + "|slide"
	}
	return a.CueID
}

func (p *activePanel) newRow(a core.ActiveCue) *activeRow {
	id, pv := a.CueID, a.Preview
	r := &activeRow{}
	r.name = widget.NewLabel("")
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.state = widget.NewLabel("")
	r.state.Importance = widget.LowImportance
	r.bar = newScrubBar(func(t float64) { p.m.exec(core.SeekCue{ID: id, Position: t, Preview: pv}) })
	r.meter = NewMeter()
	r.gr = NewReductionMeter(compMeterMaxDB, 40)
	grLabel := widget.NewLabel(i18n.T("active.reduction"))
	grLabel.SizeName = theme.SizeNameCaptionText
	grLabel.Importance = widget.LowImportance
	r.grBox = container.NewHBox(grLabel, container.NewVBox(layout.NewSpacer(), r.gr, layout.NewSpacer()))
	r.pause = widget.NewButtonWithIcon("", theme.MediaPauseIcon(), func() { p.m.exec(core.PauseCue{ID: id, Preview: pv}) })
	stop := widget.NewButtonWithIcon("", theme.MediaStopIcon(), func() { p.m.exec(core.StopCue{ID: id, Preview: pv}) })
	cut := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { p.m.exec(core.CutCue{ID: id, Preview: pv}) })
	r.pause.Importance, stop.Importance, cut.Importance = widget.LowImportance, widget.LowImportance, widget.LowImportance
	buttons := []fyne.CanvasObject{fixedWidth(120, r.state)}
	if a.Slideshow && !pv {
		// Avanti e indietro a mano: mettono in pausa; la pausa riprende
		// lo scorrimento automatico (vedi specs/08-video.md#slideshow-m11f).
		prev := widget.NewButtonWithIcon("", theme.MediaSkipPreviousIcon(), func() { p.m.exec(core.StepSlideshow{ID: id, Delta: -1}) })
		next := widget.NewButtonWithIcon("", theme.MediaSkipNextIcon(), func() { p.m.exec(core.StepSlideshow{ID: id, Delta: 1}) })
		prev.Importance, next.Importance = widget.LowImportance, widget.LowImportance
		buttons = append(buttons, prev, next)
	}
	buttons = append(buttons, r.pause, stop, cut)
	right := container.NewHBox(append(buttons, r.grBox,
		container.NewVBox(layout.NewSpacer(), r.meter, layout.NewSpacer()))...)
	var left fyne.CanvasObject
	if pv {
		left = widget.NewIcon(headphonesIcon)
	}
	top := container.NewBorder(nil, nil, left, right, r.name)
	r.obj = container.NewVBox(top, r.bar, widget.NewSeparator())
	return r
}

// update allinea le righe alle cue attive e ne aggiorna avanzamento e meter.
func (p *activePanel) update(live []core.ActiveCue, now time.Time) {
	ids := make([]string, len(live))
	for i, a := range live {
		ids[i] = rowKey(a)
	}
	if !slices.Equal(ids, p.order) {
		p.box.RemoveAll()
		rows := map[string]*activeRow{}
		for _, a := range live {
			r := p.rows[rowKey(a)]
			if r == nil {
				r = p.newRow(a)
			}
			rows[rowKey(a)] = r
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
		r := p.rows[rowKey(a)]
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
		r.bar.set(a.Position, a.Length)
		rem := a.Length - a.Position
		r.bar.setAlert(a.Length > 0 && p.m.blinkSeconds > 0 && rem <= p.m.blinkSeconds &&
			a.State != engine.StatePaused && now.UnixMilli()/400%2 == 0)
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
