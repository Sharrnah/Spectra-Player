//go:build !windows && (!linux || !cgo || (wayland && !x11))

package main

import "fyne.io/fyne/v2"

const watchNativeMaximize = false

type nativePresentation struct{}

func manuallyMaximized(fyne.Window) bool { return false }

func (*nativePresentation) set(fyne.Window, bool) (bool, error) { return false, nil }
