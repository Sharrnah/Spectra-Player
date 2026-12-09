// Package windowmode controls the Windows visuals window using the native command.
package windowmode

import (
	"fmt"

	"golang.org/x/sys/windows"
)

const (
	wmSysCommand = 0x0112
	scMaximize   = 0xf030
	scRestore    = 0xf120
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	isZoomed          = user32.NewProc("IsZoomed")
	sendWindowMessage = user32.NewProc("SendMessageW")
)

// Maximized reports whether Windows considers this window maximized.
func Maximized(hwnd uintptr) bool {
	maximized, _, _ := isZoomed.Call(hwnd)
	return maximized != 0
}

// SetMaximized sends the same system command as the title-bar button. It
// does not remove window decorations, move monitors, or set a video mode.
// Call on the window's UI thread.
func SetMaximized(hwnd uintptr, on bool) error {
	if Maximized(hwnd) == on {
		return nil
	}
	command := uintptr(scRestore)
	if on {
		command = scMaximize
	}
	sendWindowMessage.Call(hwnd, wmSysCommand, command, 0)
	if Maximized(hwnd) != on {
		return fmt.Errorf("Windows did not apply the requested maximize state (%t)", on)
	}
	return nil
}
