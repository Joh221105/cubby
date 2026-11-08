package main

import (
	"syscall"
	"unsafe"
)

var setAppID = syscall.NewLazyDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")

// separateTaskbarButton gives this viewer its own taskbar button, showing
// its window's icon. Without it, Windows groups every viewer under Cubby's
// button, since they all run Cubby's executable.
func separateTaskbarButton(appID string) {
	id, err := syscall.UTF16PtrFromString("dev.john.cubby.app." + appID)
	if err != nil {
		return
	}
	_, _, _ = setAppID.Call(uintptr(unsafe.Pointer(id))) // without it, the app just groups under Cubby
}
