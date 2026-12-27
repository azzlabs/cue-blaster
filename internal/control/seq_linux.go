package control

import (
	"errors"
	"os"
)

// alsaSeqDevice is the ALSA sequencer device used by RtMidi.
const alsaSeqDevice = "/dev/snd/seq"

// midiAvailable checks that the ALSA sequencer exists before calling
// RtMidi: without it (snd-seq module not loaded, VM, container) ALSA prints an
// error on stderr at every attempt, that is every 3 s.
func midiAvailable() error {
	if _, err := os.Stat(alsaSeqDevice); errors.Is(err, os.ErrNotExist) {
		return ErrNoSequencer
	}
	return nil
}

// hasMIDIInputs and hasMIDIOutputs: RtMidi decides (see seq_windows.go).
func hasMIDIInputs() bool  { return true }
func hasMIDIOutputs() bool { return true }
