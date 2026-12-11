//go:build !linux

package control

// midiAvailable: fuori da Linux non c'è nulla da controllare in anticipo.
func midiAvailable() error { return nil }
