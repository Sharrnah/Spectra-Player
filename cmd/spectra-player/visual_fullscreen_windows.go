package main

import (
	"errors"

	"example.local/spectra-player/internal/windowmode"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

const watchNativeMaximize = true

type nativePresentation struct{ mode windowmode.Borderless }

func nativeWindowHandle(w fyne.Window) (hwnd uintptr) {
	if native, ok := w.(driver.NativeWindow); ok {
		native.RunNative(func(context any) {
			if win, ok := context.(driver.WindowsWindowContext); ok {
				hwnd = win.HWND
			}
		})
	}
	return hwnd
}

func manuallyMaximized(w fyne.Window) bool {
	hwnd := nativeWindowHandle(w)
	return hwnd != 0 && windowmode.Maximized(hwnd)
}

func (n *nativePresentation) set(w fyne.Window, on bool) (bool, error) {
	if hwnd := nativeWindowHandle(w); hwnd != 0 {
		return true, n.mode.Set(hwnd, on)
	}
	if _, ok := w.(driver.NativeWindow); ok {
		return true, errors.New("borderless fullscreen requires a visible native window")
	}
	return false, nil // Fyne's headless test driver.
}
