package control

import (
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"gitlab.com/gomidi/midi/v2/drivers/rtmididrv/imported/rtmidi"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// MIDI output for MIDI cues (see specs/10-external-control.md#midi-cues-m11g).

// ErrNoMIDIOutput: no MIDI output chosen, or the chosen one is not there.
var ErrNoMIDIOutput = i18n.NewError("err.no_midi_output")

// outPort is an open output; outDriver lists and opens outputs (rtmidi, or
// fake ones in tests).
type outPort interface {
	Send(b []byte) error
	Close()
}

type outDriver interface {
	List() ([]string, error)
	Open(index int) (outPort, error)
}

// MIDIOutput keeps the output chosen by name open and rescans the outputs every
// 3 s: if the chosen one appears (or reappears) later, it opens by itself.
type MIDIOutput struct {
	drv outDriver

	mu      sync.Mutex
	enabled bool
	want    string   // name of the chosen output ("" = none)
	names   []string // outputs present at the last scan
	port    outPort  // open (nil = no)
	open    string   // name of the open output
	err     error
	quit    chan struct{}
	kick    chan struct{}
}

// NewMIDIOutput creates the output (off, no port chosen).
func NewMIDIOutput() *MIDIOutput { return newMIDIOutput(rtmidiOut{}, midiRescan) }

func newMIDIOutput(drv outDriver, every time.Duration) *MIDIOutput {
	mo := &MIDIOutput{drv: drv, quit: make(chan struct{}), kick: make(chan struct{}, 1)}
	go mo.loop(every)
	return mo
}

// Configure turns MIDI on or off and chooses the output by name ("" =
// none).
func (mo *MIDIOutput) Configure(enabled bool, name string) {
	mo.mu.Lock()
	mo.enabled, mo.want = enabled, name
	mo.mu.Unlock()
	select {
	case mo.kick <- struct{}{}:
	default:
	}
}

// Ports returns the outputs found at the last scan.
func (mo *MIDIOutput) Ports() ([]string, error) {
	mo.mu.Lock()
	defer mo.mu.Unlock()
	return slices.Clone(mo.names), mo.err
}

// Connected reports whether the chosen output is open.
func (mo *MIDIOutput) Connected() bool {
	mo.mu.Lock()
	defer mo.mu.Unlock()
	return mo.port != nil
}

// Send sends a message on the chosen output.
func (mo *MIDIOutput) Send(b []byte) error {
	mo.mu.Lock()
	defer mo.mu.Unlock()
	if mo.port == nil {
		return ErrNoMIDIOutput
	}
	if err := mo.port.Send(b); err != nil {
		return fmt.Errorf("%w: %w", ErrNoMIDIOutput, err)
	}
	return nil
}

// Close closes the output.
func (mo *MIDIOutput) Close() {
	close(mo.quit)
	mo.mu.Lock()
	mo.closeLocked()
	mo.mu.Unlock()
}

func (mo *MIDIOutput) loop(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-mo.quit:
			return
		case <-mo.kick:
			mo.scan(true)
		case <-t.C:
			mo.scan(false)
		}
	}
}

// scan rescans the outputs and (re)opens the chosen one if the list changed,
// if the choice changed (force) or if it is not open.
func (mo *MIDIOutput) scan(force bool) {
	mo.mu.Lock()
	enabled := mo.enabled
	if !enabled {
		mo.closeLocked()
		mo.names, mo.err = nil, nil
	}
	mo.mu.Unlock()
	if !enabled {
		return
	}
	names, err := mo.drv.List()
	mo.mu.Lock()
	defer mo.mu.Unlock()
	mo.err = err
	if err != nil {
		return
	}
	changed := !slices.Equal(names, mo.names)
	mo.names = names
	if !force && !changed && (mo.port != nil) == (mo.want != "" && slices.Contains(names, mo.want)) && mo.open == mo.want {
		return
	}
	mo.closeLocked()
	i := slices.Index(names, mo.want)
	if mo.want == "" || i < 0 || !mo.enabled {
		return
	}
	p, err := mo.drv.Open(i)
	if err != nil {
		slog.Warn("MIDI: uscita non aperta", "port", mo.want, "err", err)
		return
	}
	mo.port, mo.open = p, mo.want
	slog.Info("MIDI: uscita aperta", "port", mo.want)
}

func (mo *MIDIOutput) closeLocked() {
	if mo.port != nil {
		mo.port.Close()
		mo.port, mo.open = nil, ""
	}
}

// ---------------------------------------------------------------- rtmidi

type rtmidiOut struct{}

func (rtmidiOut) List() ([]string, error) {
	if err := midiAvailable(); err != nil {
		return nil, err
	}
	if !hasMIDIOutputs() {
		return nil, nil
	}
	out, err := rtmidi.NewMIDIOutDefault()
	if err != nil {
		return nil, err
	}
	defer out.Close()
	n, err := out.PortCount()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, n)
	for i := range n {
		name, err := out.PortName(i)
		if err != nil {
			name = fmt.Sprintf("MIDI %d", i+1)
		}
		names = append(names, name)
	}
	return names, nil
}

func (rtmidiOut) Open(index int) (outPort, error) {
	out, err := rtmidi.NewMIDIOutDefault()
	if err != nil {
		return nil, err
	}
	if err := out.OpenPort(index, "Cue Blaster"); err != nil {
		_ = out.Close()
		return nil, err
	}
	return rtPort{out}, nil
}

type rtPort struct{ out rtmidi.MIDIOut }

func (p rtPort) Send(b []byte) error { return p.out.SendMessage(b) }
func (p rtPort) Close()              { _ = p.out.Close() }
