package ui

import (
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// transportBar: GO (da M4), stop tutto, stop dei soli audio / visivi,
// master della sala con meter.
type transportBar struct {
	m           *MainWindow
	next        *widget.Label
	scene       *widget.Label
	slider      *wheelSlider
	masterLabel *widget.Label
	meter       *Meter
	limiter     *limiterIndicator
	lastDrag    time.Time
	syncing     bool
	root        fyne.CanvasObject

	// Cuffia (preascolto): visibile solo quando è acceso.
	prevBox      *fyne.Container
	prevSlider   *wheelSlider
	prevLabel    *widget.Label
	prevMeter    *Meter
	prevLimiter  *limiterIndicator
	prevRoom     *widget.Button
	prevLastDrag time.Time
}

func newTransportBar(m *MainWindow) *transportBar {
	t := &transportBar{m: m}
	goBtn := newTransportButton(i18n.T("transport.go"), "", ColorPlaying, fyne.NewSize(140, 56), func() {
		m.goActive()
		m.win.Canvas().Unfocus()
	})
	t.next = widget.NewLabel(i18n.T("transport.next_none"))
	t.next.Truncation = fyne.TextTruncateEllipsis
	t.scene = widget.NewLabelWithStyle(i18n.T("transport.scene"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	t.scene.Importance = widget.WarningImportance
	t.scene.Hide()

	// Stop con il fade di panico dello show; X = stop secco di tutto (panico).
	fadeAll := newTransportButton("", svgStop, ColorFading, fyne.NewSize(56, 56), func() {
		m.exec(core.StopAll{})
		m.win.Canvas().Unfocus()
	})
	cutAll := newTransportButton("", svgCut, ColorError, fyne.NewSize(56, 56), func() {
		m.exec(core.CutAll{})
		m.win.Canvas().Unfocus()
	})

	// Stop dei soli audio o dei soli visivi, ognuno con il fade-out della sua cue.
	stopVisual := newTransportButton("", svgStopVisual, ColorStopKind, fyne.NewSize(56, 56), func() {
		m.exec(core.StopVisual{})
		m.win.Canvas().Unfocus()
	})
	stopAudio := newTransportButton("", svgStopAudio, ColorStopKind, fyne.NewSize(56, 56), func() {
		m.exec(core.StopAudio{})
		m.win.Canvas().Unfocus()
	})
	// Tooltip con nome e scorciatoia (letti al passaggio del mouse: le
	// scorciatoie si cambiano nelle impostazioni).
	goBtn.withTip(m.tips, func() string { return m.keys.tipWith("go", i18n.T("transport.tip_go")) })
	fadeAll.withTip(m.tips, func() string { return m.keys.tip("stop_all") })
	cutAll.withTip(m.tips, func() string { return m.keys.tip("cut_all") })
	stopVisual.withTip(m.tips, func() string { return m.keys.tip("stop_visual") })
	stopAudio.withTip(m.tips, func() string { return m.keys.tip("stop_audio") })
	gap := canvas.NewRectangle(color.Transparent)
	gap.SetMinSize(fyne.NewSize(8, 0))

	t.slider = newWheelSlider(masterMinDB, masterMaxDB, 0.5, 1)
	t.masterLabel = widget.NewLabel(formatDB(0))
	t.slider.OnChanged = func(v float64) {
		if t.syncing {
			return
		}
		t.lastDrag = time.Now()
		db := v
		if v <= masterMinDB {
			db = dsp.MinDB
		}
		t.masterLabel.SetText(formatDB(db))
		m.setMaster(db)
	}
	t.slider.OnChangeEnded = func(float64) { m.win.Canvas().Unfocus() }
	t.meter = NewMeter()
	t.limiter = newLimiterIndicator()

	t.prevSlider = newWheelSlider(masterMinDB, masterMaxDB, 0.5, 1)
	t.prevLabel = widget.NewLabel(formatDB(0))
	t.prevSlider.OnChanged = func(v float64) {
		if t.syncing {
			return
		}
		t.prevLastDrag = time.Now()
		db := v
		if v <= masterMinDB {
			db = dsp.MinDB
		}
		t.prevLabel.SetText(formatDB(db))
		m.exec(core.SetPreviewVolume{DB: db})
	}
	t.prevSlider.OnChangeEnded = func(float64) { m.win.Canvas().Unfocus() }
	t.prevMeter = NewMeter()
	t.prevLimiter = newLimiterIndicator()
	t.prevRoom = widget.NewButton(i18n.T("transport.room"), func() {
		m.togglePreviewRoom()
		m.win.Canvas().Unfocus()
	})
	// Con il preascolto acceso la cuffia sta in una riga sopra la sala.
	bold := func(s string) fyne.CanvasObject {
		return fixedWidth(64, widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	}
	t.prevBox = container.NewHBox(
		bold(i18n.T("transport.master_preview")),
		fixedWidth(200, t.prevSlider),
		fixedWidth(80, t.prevLabel),
		container.NewVBox(layout.NewSpacer(), t.prevMeter, layout.NewSpacer()),
		t.prevLimiter.root,
		t.prevRoom,
	)
	t.prevBox.Hide()

	master := container.NewVBox(layout.NewSpacer(), t.prevBox, container.NewHBox(
		bold(i18n.T("transport.master_main")),
		fixedWidth(200, t.slider),
		fixedWidth(80, t.masterLabel),
		container.NewVBox(layout.NewSpacer(), t.meter, layout.NewSpacer()),
		t.limiter.root,
	), layout.NewSpacer())
	left := container.NewHBox(goBtn, fadeAll, cutAll, gap, stopVisual, stopAudio, container.NewCenter(t.scene))
	// "Prossima: …" centrata in verticale rispetto ai pulsanti.
	t.root = container.NewBorder(nil, nil, left, master,
		container.NewVBox(layout.NewSpacer(), t.next, layout.NewSpacer()))
	return t
}

func (t *transportBar) object() fyne.CanvasObject { return t.root }

// refresh allinea il fader al volume dello show (non mentre lo si trascina).
func (t *transportBar) refresh() {
	if q := t.m.playheadCue(); q != nil {
		t.next.SetText(i18n.T("transport.next", q.Number+" · "+q.Name))
	} else if t.m.collection() != nil && len(t.m.collection().Cues) > 0 {
		t.next.SetText(i18n.T("transport.next_end"))
	} else {
		t.next.SetText(i18n.T("transport.next_none"))
	}
	if t.m.snap.SceneMode {
		t.scene.Show()
	} else {
		t.scene.Hide()
	}

	t.refreshPreview()
	if time.Since(t.lastDrag) < 500*time.Millisecond {
		return
	}
	db := t.m.snap.Show.Settings.Outputs.Main.VolumeDB
	t.syncing = true
	t.slider.SetValue(math.Max(masterMinDB, math.Min(masterMaxDB, db)))
	t.syncing = false
	t.masterLabel.SetText(formatDB(db))
}

// refreshPreview mostra il gruppo della cuffia se il preascolto è acceso.
func (t *transportBar) refreshPreview() {
	if !t.m.snap.PreviewOn {
		t.prevBox.Hide()
		return
	}
	t.prevBox.Show()
	if t.m.prev.Room() {
		t.prevRoom.Importance = widget.HighImportance
	} else {
		t.prevRoom.Importance = widget.LowImportance
	}
	t.prevRoom.Refresh()
	if time.Since(t.prevLastDrag) < 500*time.Millisecond {
		return
	}
	db := t.m.snap.Show.Settings.Outputs.Preview.VolumeDB
	t.syncing = true
	t.prevSlider.SetValue(math.Max(masterMinDB, math.Min(masterMaxDB, db)))
	t.syncing = false
	t.prevLabel.SetText(formatDB(db))
}
