package control

import "syscall"

// winmm.dll is the Windows MIDI library also used by RtMidi (WinMM).
var (
	winmm           = syscall.NewLazyDLL("winmm.dll")
	procMidiInDevs  = winmm.NewProc("midiInGetNumDevs")
	procMidiOutDevs = winmm.NewProc("midiOutGetNumDevs")
)

// midiAvailable: on Windows WinMM is always there.
func midiAvailable() error { return nil }

// hasMIDIInputs reports whether WinMM sees at least one input. It must be asked
// before creating an RtMidi client: without inputs MidiInWinMM::initialize prints
// "no MIDI input devices currently available" on stderr at every rescan,
// that is every 3 s.
func hasMIDIInputs() bool { return winmmCount(procMidiInDevs) > 0 }

// hasMIDIOutputs: like hasMIDIInputs, for outputs.
func hasMIDIOutputs() bool { return winmmCount(procMidiOutDevs) > 0 }

// winmmCount calls a *GetNumDevs function; if winmm.dll does not load
// it returns 1, so RtMidi decides as before.
func winmmCount(p *syscall.LazyProc) uintptr {
	if p.Find() != nil {
		return 1
	}
	n, _, _ := p.Call()
	return n
}
