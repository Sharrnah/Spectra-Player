package main

import (
	"errors"

	"example.local/spectra-player/internal/windowmode"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

const useWindowMaximize = true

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

func nativeMaximized(w fyne.Window) (active, supported bool) {
	hwnd := nativeWindowHandle(w)
	return hwnd != 0 && windowmode.Maximized(hwnd), hwnd != 0
}

func setNativeMaximized(w fyne.Window, on bool) (bool, error) {
	if hwnd := nativeWindowHandle(w); hwnd != 0 {
		return true, windowmode.SetMaximized(hwnd, on)
	}
	if _, ok := w.(driver.NativeWindow); ok {
		return true, errors.New("maximizing requires a visible native window")
	}
	return false, nil // Fyne's headless test driver.
}
