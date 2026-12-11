//go:build !windows

package main

// fatalDialog: fuori da Windows il messaggio resta nel log (stderr è visibile
// da terminale e nei log di sistema).
func fatalDialog(title, msg string) {}
