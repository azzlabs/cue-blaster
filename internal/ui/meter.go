package ui

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

const (
	meterFloorDB   = -60.0
	meterDecayDBs  = 20.0 // decadimento del picco, dB al secondo
	meterClipHold  = 2 * time.Second
	meterYellowDB  = -12.0
	meterRedDB     = -3.0
	meterMinWidth  = 120
	meterMinHeight = 10
)

// Meter è un indicatore di picco orizzontale con decadimento e indicatore di
// clip (vedi specs/03-audio-engine.md#meters). Va aggiornato con Push dal
// thread della UI.
type Meter struct {
	widget.BaseWidget

	levelDB  float64
	last     time.Time
	clipTill time.Time
}

// NewMeter crea un meter a riposo.
func NewMeter() *Meter {
	m := &Meter{levelDB: meterFloorDB}
	m.ExtendBaseWidget(m)
	return m
}

// Push aggiunge una lettura di picco lineare. Da chiamare nel thread della UI.
func (m *Meter) Push(peak float64, now time.Time) {
	db := dsp.LinearToDB(peak)
	if !m.last.IsZero() {
		decayed := m.levelDB - meterDecayDBs*now.Sub(m.last).Seconds()
		if db < decayed {
			db = decayed
		}
	}
	if db < meterFloorDB {
		db = meterFloorDB
	}
	m.levelDB, m.last = db, now
	if peak >= 1 {
		m.clipTill = now.Add(meterClipHold)
	}
	m.Refresh()
}

func (m *Meter) fraction() float32 {
	return float32((m.levelDB - meterFloorDB) / -meterFloorDB)
}

func (m *Meter) barColor() color.Color {
	switch {
	case m.levelDB >= meterRedDB:
		return ColorError
	case m.levelDB >= meterYellowDB:
		return ColorFading
	default:
		return ColorPlaying
	}
}

// CreateRenderer implementa fyne.Widget.
func (m *Meter) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	bar := canvas.NewRectangle(ColorPlaying)
	clip := canvas.NewRectangle(ColorError)
	return &meterRenderer{m: m, bg: bg, bar: bar, clip: clip}
}

type meterRenderer struct {
	m             *Meter
	bg, bar, clip *canvas.Rectangle
}

const clipWidth = 6

func (r *meterRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))
	usable := size.Width - clipWidth - 2
	r.bar.Move(fyne.NewPos(0, 0))
	r.bar.Resize(fyne.NewSize(usable*r.m.fraction(), size.Height))
	r.clip.Move(fyne.NewPos(size.Width-clipWidth, 0))
	r.clip.Resize(fyne.NewSize(clipWidth, size.Height))
}

func (r *meterRenderer) MinSize() fyne.Size { return fyne.NewSize(meterMinWidth, meterMinHeight) }

func (r *meterRenderer) Refresh() {
	r.bg.FillColor = theme.Color(theme.ColorNameInputBackground) // anche al cambio di tema
	r.bar.FillColor = r.m.barColor()
	if time.Now().Before(r.m.clipTill) {
		r.clip.FillColor = ColorError
	} else {
		r.clip.FillColor = theme.Color(theme.ColorNameDisabled)
	}
	r.Layout(r.m.Size())
	canvas.Refresh(r.m)
}

func (r *meterRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.bar, r.clip}
}

func (r *meterRenderer) Destroy() {}
