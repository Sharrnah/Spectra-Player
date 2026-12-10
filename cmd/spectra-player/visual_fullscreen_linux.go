//go:build cgo && (!wayland || x11)

package main

import (
	"errors"

	"example.local/spectra-player/internal/windowmode"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

const watchNativeMaximize = false

type nativePresentation struct{ requested bool }

func manuallyMaximized(fyne.Window) bool { return false }

func (p *nativePresentation) set(w fyne.Window, on bool) (bool, error) {
	if !on && !p.requested {
		return false, nil // Entered through Fyne, so let Fyne restore the window.
	}
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return false, nil
	}
	var x11 bool
	var handle uintptr
	native.RunNative(func(ctx any) {
		if window, ok := ctx.(driver.X11WindowContext); ok {
			x11, handle = true, window.WindowHandle
		}
	})
	if !x11 {
		return false, nil // Native Wayland already delegates fullscreen to its compositor.
	}
	if handle == 0 {
		return true, errors.New("borderless fullscreen requires a visible X11 window")
	}
	supported, err := windowmode.RequestX11Fullscreen(handle, on)
	if err != nil {
		return true, err
	}
	if !supported {
		if p.requested {
			return true, errors.New("X11 window manager stopped supporting fullscreen")
		}
		return false, nil
	}
	p.requested = on
	return true, nil
}
