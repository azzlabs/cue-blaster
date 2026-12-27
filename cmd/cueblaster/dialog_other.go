//go:build !windows

package main

// fatalDialog: outside Windows the message stays in the log (stderr is visible
// from a terminal and in the system logs).
func fatalDialog(title, msg string) {}
