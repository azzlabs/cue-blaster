package main

import (
	"syscall"
	"unsafe"
)

// fatalDialog mostra un messaggio di errore nativo: serve quando la finestra
// di fyne non si può aprire, e un exe GUI non ha una console dove scrivere.
func fatalDialog(title, msg string) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(msg)
	if err1 != nil || err2 != nil {
		return
	}
	const mbIconError, mbSetForeground = 0x10, 0x10000
	box := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	_, _, _ = box.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError|mbSetForeground)
}
