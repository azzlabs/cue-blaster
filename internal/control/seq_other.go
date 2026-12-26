//go:build !linux && !windows

package control

// midiAvailable: fuori da Linux non c'è nulla da controllare in anticipo.
func midiAvailable() error { return nil }

// hasMIDIInputs e hasMIDIOutputs: decide RtMidi (vedi seq_windows.go).
func hasMIDIInputs() bool  { return true }
func hasMIDIOutputs() bool { return true }
