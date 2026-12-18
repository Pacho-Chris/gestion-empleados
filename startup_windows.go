//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	messageBoxWProc = user32.NewProc("MessageBoxW")
)

// showStartupError displays a native Windows error dialog so a GUI launch
// failure is visible even though the app has no console.
func showStartupError(msg string) {
	title, err := syscall.UTF16PtrFromString("Gestión de Empleados")
	if err != nil {
		return
	}
	text, err := syscall.UTF16PtrFromString(msg)
	if err != nil {
		return
	}
	const mbOK = 0x00000000
	const mbIconError = 0x00000010
	_, _, _ = messageBoxWProc.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbOK|mbIconError)
}
