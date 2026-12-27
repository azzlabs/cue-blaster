//go:build !linux && !windows

package control

// midiAvailable: outside Linux there is nothing to check in advance.
func midiAvailable() error { return nil }

// hasMIDIInputs and hasMIDIOutputs: RtMidi decides (see seq_windows.go).
func hasMIDIInputs() bool  { return true }
func hasMIDIOutputs() bool { return true }
