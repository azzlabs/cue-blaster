//go:build !darwin && !linux

package engine

// On these systems asynchronous preemption does not use signals.
func blockPreemptSignal() {}
