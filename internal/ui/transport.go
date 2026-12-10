package ui

import (
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// transportBar: GO (da M4), stop tutto, master della sala con meter.
type transportBar struct {
	m           *MainWindow
	goBtn       *bigButtonWidget
	next        *widget.Label
	scene       *widget.Label
	slider      *widget.Slider
	masterLabel *widget.Label
	meter       *Meter
	limiter     *limiterIndicator
	lastDrag    time.Time
	syncing     bool
	root        fyne.CanvasObject
}

func newTransportBar(m *MainWindow) *transportBar {
	t := &transportBar{m: m}
	t.goBtn = bigButton(i18n.T("transport.go"), color.White, fyne.NewSize(150, 56))
	t.goBtn.button.Importance = widget.SuccessImportance
	t.goBtn.button.OnTapped = func() {
		m.goActive()
		m.win.Canvas().Unfocus()
	}
	t.next = widget.NewLabel(i18n.T("transport.next_none"))
	t.next.Truncation = fyne.TextTruncateEllipsis
	t.scene = widget.NewLabelWithStyle(i18n.T("transport.scene"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	t.scene.Importance = widget.WarningImportance
	t.scene.Hide()

	stopAll := widget.NewButtonWithIcon(i18n.T("transport.stop_all"), theme.MediaStopIcon(), m.panic)
	stopAll.Importance = widget.DangerImportance

	t.slider = widget.NewSlider(masterMinDB, masterMaxDB)
	t.slider.Step = 0.5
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

	master := container.NewHBox(
		widget.NewLabelWithStyle(i18n.T("transport.master_main"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		fixedWidth(200, t.slider),
		fixedWidth(80, t.masterLabel),
		container.NewVBox(layout.NewSpacer(), t.meter, layout.NewSpacer()),
		t.limiter.root,
	)
	left := container.NewHBox(t.goBtn.obj, container.NewCenter(stopAll), container.NewCenter(t.scene))
	t.root = container.NewBorder(nil, nil, left, master, t.next)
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

	if time.Since(t.lastDrag) < 500*time.Millisecond {
		return
	}
	db := t.m.snap.Show.Settings.Outputs.Main.VolumeDB
	t.syncing = true
	t.slider.SetValue(math.Max(masterMinDB, math.Min(masterMaxDB, db)))
	t.syncing = false
	t.masterLabel.SetText(formatDB(db))
}
