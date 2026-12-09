package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// inspectorPanel mostra i dati della cue selezionata. In M2 è in sola
// lettura; la modifica arriva in M3.
type inspectorPanel struct {
	m           *MainWindow
	form        *widget.Form
	values      map[string]*widget.Label
	placeholder fyne.CanvasObject
	root        fyne.CanvasObject
}

var inspectorFields = []string{"name", "number", "file", "format", "duration", "volume", "fades", "status"}

func newInspectorPanel(m *MainWindow) *inspectorPanel {
	p := &inspectorPanel{m: m, values: map[string]*widget.Label{}}
	p.form = widget.NewForm()
	for _, f := range inspectorFields {
		l := widget.NewLabel("")
		l.Wrapping = fyne.TextWrapBreak
		p.values[f] = l
		p.form.Append(i18n.T("inspector."+f), l)
	}
	p.placeholder = placeholder(i18n.T("inspector.empty"))
	p.root = container.NewBorder(sectionTitle(i18n.T("inspector.title")), nil, nil, nil,
		container.NewStack(p.placeholder, container.NewVScroll(p.form)))
	return p
}

func (p *inspectorPanel) object() fyne.CanvasObject { return p.root }

func (p *inspectorPanel) refresh() {
	q := p.m.selectedCue()
	if q == nil {
		p.form.Hide()
		p.placeholder.Show()
		return
	}
	p.placeholder.Hide()
	p.form.Show()
	set := func(k, v string) { p.values[k].SetText(v) }
	set("name", q.Name)
	set("number", q.Number)
	file := ""
	if q.AudioFile != nil {
		file = *q.AudioFile
	}
	set("file", file)
	if a := q.Analysis; a != nil && a.SampleRate > 0 {
		set("format", i18n.T("inspector.format_value", a.SampleRate, a.Channels))
	} else {
		set("format", "—")
	}
	if d, ok := q.Duration(); ok {
		set("duration", formatTime(d))
	} else {
		set("duration", "—")
	}
	set("volume", formatVolume(q.GainDB())+" dB")
	set("fades", fmt.Sprintf("%s s / %s s", formatSeconds(q.FadeIn), formatSeconds(q.FadeOut)))
	set("status", statusLabel(p.m.snap.Status[q.ID], p.m.snap.Active[q.ID]))
}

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
	}
	return "—"
}
