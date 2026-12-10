//go:build !darwin && !linux

package engine

// Su questi sistemi la prelazione asincrona non usa segnali.
func blockPreemptSignal() {}
