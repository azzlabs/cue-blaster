package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/control"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Scheda "Controllo esterno" delle impostazioni (vedi
// specs/10-controllo-esterno.md#impostazioni).
func (s *settingsWindow) external() fyne.CanvasObject {
	x := s.m.ext
	return container.NewVBox(
		newSectionHeader(i18n.T("ext.midi")).obj,
		s.midiPorts(x),
		s.midiOutput(x),
		newSectionHeader(i18n.T("ext.globals")).obj,
		hint(i18n.T("ext.globals_hint")),
		s.midiGlobals(x),
		newSectionHeader(i18n.T("ext.osc")).obj,
		s.oscGroup(x),
		newSectionHeader(i18n.T("ext.monitor")).obj,
		s.monitor(x),
	)
}

func (s *settingsWindow) midiPorts(x *external) fyne.CanvasObject {
	enable := s.check(i18n.T("ext.midi_on"), prefMIDIEnabled, true, func(bool) { x.applyMIDI() })
	list := container.NewVBox()
	status := widget.NewLabel("")
	var last []control.PortInfo
	rebuild := func() {
		ports, err := x.midi.Ports()
		if errors.Is(err, control.ErrNoSequencer) {
			status.SetText(i18n.T("ext.midi_no_seq"))
		} else if err != nil {
			status.SetText(i18n.T("ext.midi_error", err))
		} else if len(ports) == 0 {
			status.SetText(i18n.T("ext.midi_none"))
		} else {
			status.SetText("")
		}
		if slices.Equal(ports, last) {
			return
		}
		last = ports
		list.RemoveAll()
		for _, p := range ports {
			name := p.Name
			c := widget.NewCheck(name, func(on bool) {
				ex := slices.DeleteFunc(x.excluded(), func(n string) bool { return n == name })
				if !on {
					ex = append(ex, name)
				}
				data, _ := json.Marshal(ex)
				s.p.SetString(prefMIDIExcluded, string(data))
				x.applyMIDI()
			})
			c.SetChecked(!p.Excluded)
			list.Add(c)
		}
	}
	rebuild()
	s.poll = append(s.poll, rebuild)
	return container.NewVBox(enable, list, status, hint(i18n.T("ext.midi_hint")))
}

// midiOutput è la scelta dell'uscita delle cue MIDI (vedi
// specs/10-controllo-esterno.md#uscita-midi), per nome.
func (s *settingsWindow) midiOutput(x *external) fyne.CanvasObject {
	none := i18n.T("ext.midi_out_none")
	sel := widget.NewSelect(nil, nil)
	status := widget.NewLabel("")
	var last []string
	rebuild := func() {
		want := s.p.String(prefMIDIOutput)
		ports, _ := x.out.Ports()
		opts := append([]string{none}, ports...)
		if want != "" && !slices.Contains(ports, want) {
			opts = append(opts, want) // scelta ma non collegata: resta visibile
		}
		switch {
		case want == "":
			status.SetText("")
		case x.out.Connected():
			status.SetText(i18n.T("ext.midi_out_ok"))
			status.Importance = widget.SuccessImportance
		default:
			status.SetText(i18n.T("ext.midi_out_missing"))
			status.Importance = widget.WarningImportance
		}
		status.Refresh()
		if slices.Equal(opts, last) {
			return
		}
		last = opts
		sel.OnChanged = nil
		sel.Options = opts
		if want == "" {
			sel.SetSelected(none)
		} else {
			sel.SetSelected(want)
		}
		sel.OnChanged = func(v string) {
			if v == none {
				v = ""
			}
			s.p.SetString(prefMIDIOutput, v)
			x.applyMIDI()
		}
		sel.Refresh()
	}
	rebuild()
	s.poll = append(s.poll, rebuild)
	return container.NewVBox(
		widget.NewForm(widget.NewFormItem(i18n.T("ext.midi_out"), container.NewBorder(nil, nil, nil, status, sel))),
		hint(i18n.T("ext.midi_out_hint")))
}

func (s *settingsWindow) midiGlobals(x *external) fyne.CanvasObject {
	m := s.m
	box := container.NewVBox()
	var rows []func()
	for _, id := range control.GlobalActions {
		name := widget.NewLabel(actionLabel(id))
		name.Truncation = fyne.TextTruncateEllipsis
		cur := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		update := func() {
			if t, ok := m.midiBindings()[id]; ok {
				cur.SetText(control.Describe(t))
			} else {
				cur.SetText("—")
			}
		}
		update()
		rows = append(rows, update)
		var learn *widget.Button
		learn = widget.NewButtonWithIcon(i18n.T("ext.learn"), theme.MediaRecordIcon(), func() {
			if learn.Importance == widget.HighImportance { // secondo click: annulla
				x.router.Learn(nil)
				learn.Importance = widget.MediumImportance
				learn.SetText(i18n.T("ext.learn"))
				return
			}
			learn.Importance = widget.HighImportance
			learn.SetText(i18n.T("ext.learning"))
			x.router.Learn(func(t show.MIDITrigger) {
				fyne.Do(func() {
					learn.Importance = widget.MediumImportance
					learn.SetText(i18n.T("ext.learn"))
					if control.IsFader(id) && t.Type != show.MIDICC {
						m.showWarning(i18n.T("ext.fader_needs_cc"))
						return
					}
					b := m.midiBindings()
					for other, ob := range b {
						if ob == t && other != id {
							delete(b, other) // il messaggio passa a questa azione
						}
					}
					b[id] = t
					m.setMIDIBindings(b)
					for _, f := range rows {
						f()
					}
				})
			})
		})
		clearB := widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() {
			b := m.midiBindings()
			delete(b, id)
			m.setMIDIBindings(b)
			update()
		})
		clearB.Importance = widget.LowImportance
		right := container.NewHBox(fixedWidth(190, cur), learn, clearB)
		box.Add(container.NewBorder(nil, nil, nil, right, name))
	}
	return box
}

func (s *settingsWindow) oscGroup(x *external) fyne.CanvasObject {
	enable := s.check(i18n.T("ext.osc_on"), prefOSCEnabled, false, nil)
	local := s.check(i18n.T("ext.osc_local"), prefOSCLocal, false, nil)
	port := widget.NewEntry()
	port.SetText(strconv.Itoa(s.p.IntWithFallback(prefOSCPort, control.DefaultOSCPort)))
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	show := func() {
		p := s.p.IntWithFallback(prefOSCPort, control.DefaultOSCPort)
		switch {
		case x.oscErr != nil:
			status.Importance = widget.DangerImportance
			status.SetText(x.oscErr.Error())
		case x.osc == nil:
			status.Importance = widget.MediumImportance
			status.SetText(i18n.T("ext.osc_off"))
		case s.p.BoolWithFallback(prefOSCLocal, false):
			status.Importance = widget.MediumImportance
			status.SetText(i18n.T("ext.osc_listening", fmt.Sprintf("127.0.0.1:%d", p)))
		default:
			addrs := control.LocalAddresses()
			for i, a := range addrs {
				addrs[i] = fmt.Sprintf("%s:%d", a, p)
			}
			status.Importance = widget.MediumImportance
			status.SetText(i18n.T("ext.osc_listening", strings.Join(addrs, ", ")))
		}
	}
	apply := func() {
		x.applyOSC()
		show()
	}
	enable.OnChanged = func(on bool) { s.p.SetBool(prefOSCEnabled, on); apply() }
	local.OnChanged = func(on bool) { s.p.SetBool(prefOSCLocal, on); apply() }
	port.OnSubmitted = func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1024 || n > 65535 {
			port.SetText(strconv.Itoa(s.p.IntWithFallback(prefOSCPort, control.DefaultOSCPort)))
			s.m.showWarning(i18n.T("ext.osc_bad_port"))
			return
		}
		s.p.SetInt(prefOSCPort, n)
		apply()
	}
	show()
	warn := widget.NewLabel(i18n.T("ext.osc_warning"))
	warn.Wrapping = fyne.TextWrapWord
	warn.Importance = widget.WarningImportance
	return container.NewVBox(enable,
		formItems(fi(i18n.T("ext.osc_port"), fixedWidth(120, port)), fi("", local)),
		status, warn, hint(i18n.T("ext.osc_hint")))
}

func (s *settingsWindow) monitor(x *external) fyne.CanvasObject {
	text := widget.NewLabel("")
	text.Wrapping = fyne.TextWrapWord
	var lastTime time.Time
	update := func() {
		log := x.router.Log()
		if len(log) > 0 && log[0].Time.Equal(lastTime) {
			return
		}
		if len(log) == 0 {
			text.SetText(i18n.T("ext.monitor_empty"))
			return
		}
		lastTime = log[0].Time
		var b strings.Builder
		for _, e := range log {
			fmt.Fprintf(&b, "%s  %s  %s  →  %s\n", e.Time.Format("15:04:05"), e.Source, e.Text, e.Result)
		}
		text.SetText(strings.TrimRight(b.String(), "\n"))
	}
	update()
	s.poll = append(s.poll, update)
	return text
}
