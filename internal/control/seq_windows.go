package control

import "syscall"

// winmm.dll è la libreria MIDI di Windows usata anche da RtMidi (WinMM).
var (
	winmm           = syscall.NewLazyDLL("winmm.dll")
	procMidiInDevs  = winmm.NewProc("midiInGetNumDevs")
	procMidiOutDevs = winmm.NewProc("midiOutGetNumDevs")
)

// midiAvailable: su Windows WinMM c'è sempre.
func midiAvailable() error { return nil }

// hasMIDIInputs dice se WinMM vede almeno un ingresso. Va chiesto prima di
// creare un client RtMidi: senza ingressi MidiInWinMM::initialize stampa
// "no MIDI input devices currently available" su stderr a ogni rilettura,
// cioè ogni 3 s.
func hasMIDIInputs() bool { return winmmCount(procMidiInDevs) > 0 }

// hasMIDIOutputs: come hasMIDIInputs, per le uscite.
func hasMIDIOutputs() bool { return winmmCount(procMidiOutDevs) > 0 }

// winmmCount chiama una funzione *GetNumDevs; se winmm.dll non si carica
// restituisce 1, così decide RtMidi come prima.
func winmmCount(p *syscall.LazyProc) uintptr {
	if p.Find() != nil {
		return 1
	}
	n, _, _ := p.Call()
	return n
}
