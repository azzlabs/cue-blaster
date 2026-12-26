package control

import (
	"errors"
	"os"
)

// alsaSeqDevice è il dispositivo del sequencer ALSA usato da RtMidi.
const alsaSeqDevice = "/dev/snd/seq"

// midiAvailable controlla che il sequencer ALSA esista prima di chiamare
// RtMidi: senza (modulo snd-seq non caricato, VM, container) ALSA stampa un
// errore su stderr a ogni tentativo, cioè ogni 3 s.
func midiAvailable() error {
	if _, err := os.Stat(alsaSeqDevice); errors.Is(err, os.ErrNotExist) {
		return ErrNoSequencer
	}
	return nil
}

// hasMIDIInputs e hasMIDIOutputs: decide RtMidi (vedi seq_windows.go).
func hasMIDIInputs() bool  { return true }
func hasMIDIOutputs() bool { return true }
