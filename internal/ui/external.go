package ui

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/control"
	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// External control: MIDI and OSC (see specs/10-external-control.md).

// External control preferences.
const (
	prefMIDIEnabled  = "control.midi.enabled"
	prefMIDIExcluded = "control.midi.excluded" // JSON: names of the excluded inputs
	prefMIDIBindings = "control.midi.bindings" // JSON: action → message
	prefMIDIOutput   = "control.midi.output"   // name of the output for MIDI cues ("" = none)
	prefOSCEnabled   = "control.osc.enabled"
	prefOSCPort      = "control.osc.port"
	prefOSCLocal     = "control.osc.local_only"
)

// external holds router, MIDI inputs and OSC server.
type external struct {
	m      *MainWindow
	router *control.Router
	midi   *control.MIDIInputs
	out    *control.MIDIOutput // output for MIDI cues (M11g)
	osc    *control.OSCServer
	oscErr error

	midiLabel, oscLabel *widget.Label
}

// extHost is the app as seen by the router: actions go to the UI thread.
type extHost struct{ m *MainWindow }

func (h extHost) Action(id string, v float64) {
	m := h.m
	fyne.Do(func() {
		switch id {
		case control.FaderMaster:
			m.setMaster(v)
		case control.FaderPreview:
			if m.snap.PreviewOn {
				m.exec(core.SetPreviewVolume{DB: v})
			}
		case "collection_prev", "collection_next":
			m.stepCollection(map[bool]int{true: -1, false: 1}[id == "collection_prev"])
		default:
			if a := m.keys.byID[id]; a != nil {
				a.run()
			}
		}
	})
}

func (h extHost) ActiveCollection() string {
	var id string
	fyne.DoAndWait(func() { id = h.m.colID })
	return id
}

func (h extHost) SelectCollection(id string) {
	fyne.Do(func() {
		h.m.selectCollection(id)
		h.m.sidebar.refresh()
	})
}

// stepCollection switches to the previous or next collection.
func (m *MainWindow) stepCollection(delta int) {
	cols := m.snap.Show.Collections
	_, i := m.snap.Show.Collection(m.colID)
	if j := i + delta; i >= 0 && j >= 0 && j < len(cols) {
		m.selectCollectionN(j)
	}
}

// startExternal starts external control according to the preferences.
func (m *MainWindow) startExternal() {
	x := &external{m: m}
	x.router = control.NewRouter(m.core, extHost{m})
	x.router.SetBindings(m.midiBindings())
	x.midi = control.NewMIDIInputs(x.router.HandleMIDI)
	x.out = control.NewMIDIOutput()
	m.core.SetMIDIOut(x.out)
	x.midiLabel = widget.NewLabel("MIDI")
	x.oscLabel = widget.NewLabel("OSC")
	for _, l := range []*widget.Label{x.midiLabel, x.oscLabel} {
		l.Importance = widget.LowImportance
		l.Hide()
	}
	m.ext = x
	m.statusRight.Add(x.midiLabel)
	m.statusRight.Add(x.oscLabel)
	x.applyMIDI()
	x.applyOSC()
}

func (x *external) close() {
	x.m.core.SetMIDIOut(nil)
	x.out.Close()
	x.midi.Close()
	if x.osc != nil {
		x.osc.Close()
	}
}

func (m *MainWindow) midiBindings() map[string]show.MIDITrigger {
	b := map[string]show.MIDITrigger{}
	_ = json.Unmarshal([]byte(m.app.Preferences().String(prefMIDIBindings)), &b)
	return b
}

func (m *MainWindow) setMIDIBindings(b map[string]show.MIDITrigger) {
	data, _ := json.Marshal(b)
	m.app.Preferences().SetString(prefMIDIBindings, string(data))
	m.ext.router.SetBindings(b)
}

func (x *external) excluded() []string {
	var out []string
	_ = json.Unmarshal([]byte(x.m.app.Preferences().String(prefMIDIExcluded)), &out)
	return out
}

// applyMIDI realigns the MIDI inputs with the preferences.
func (x *external) applyMIDI() {
	p := x.m.app.Preferences()
	on := p.BoolWithFallback(prefMIDIEnabled, true)
	x.midi.Configure(on, x.excluded())
	x.out.Configure(on, p.String(prefMIDIOutput))
	showIf(x.midiLabel, on)
}

// applyOSC (re)opens the OSC server according to the preferences.
func (x *external) applyOSC() {
	p := x.m.app.Preferences()
	if x.osc != nil {
		x.osc.Close()
		x.osc = nil
	}
	x.oscErr = nil
	on := p.BoolWithFallback(prefOSCEnabled, false)
	showIf(x.oscLabel, on)
	if !on {
		return
	}
	port := p.IntWithFallback(prefOSCPort, control.DefaultOSCPort)
	s, err := control.ListenOSC(port, p.BoolWithFallback(prefOSCLocal, false), x.router.HandleOSC, x.router.Malformed)
	if err != nil {
		x.oscErr = fmt.Errorf("OSC: porta %d: %w", port, err)
		slog.Warn("OSC non avviato", "err", err)
		return
	}
	x.osc = s
	slog.Info("OSC in ascolto", "port", port)
}

// updateActivity briefly lights up the MIDI/OSC indicators of the status
// bar at every message (called at ~30 Hz).
func (x *external) updateActivity(now time.Time) {
	midi, osc := x.router.Activity()
	set := func(l *widget.Label, last time.Time, failed bool) {
		imp := widget.LowImportance
		switch {
		case failed:
			imp = widget.DangerImportance
		case now.Sub(last) < 150*time.Millisecond:
			imp = widget.SuccessImportance
		}
		if l.Importance != imp {
			l.Importance = imp
			l.Refresh()
		}
	}
	set(x.midiLabel, midi, false)
	set(x.oscLabel, osc, x.oscErr != nil)
}

// learnTrigger asks for the next MIDI message for cue id (Learn
// in the inspector); done is called on the UI thread.
func (m *MainWindow) learnTrigger(id string, done func()) {
	m.ext.router.Learn(func(t show.MIDITrigger) {
		fyne.Do(func() {
			defer done()
			for action, b := range m.ext.router.Bindings() {
				if b == t {
					m.showWarning(i18n.T("ext.learn_global", control.Describe(t), m.keys.byID[action].labelOr(action)))
				}
			}
			for _, col := range m.snap.Show.Collections {
				for _, q := range col.Cues {
					if q.ID != id && q.MIDITrigger() != nil && *q.MIDITrigger() == t {
						m.showWarning(i18n.T("ext.learn_shared", control.Describe(t), q.Number+" · "+q.Name))
					}
				}
			}
			m.exec(core.UpdateCues{IDs: []string{id}, Fields: core.CueFields{MIDITrigger: &t}})
		})
	})
}

func showIf(o fyne.CanvasObject, on bool) {
	if on {
		o.Show()
	} else {
		o.Hide()
	}
}
