//go:build !windows

package main

import "fyne.io/fyne/v2"

const useWindowMaximize = false

func nativeMaximized(fyne.Window) (bool, bool) { return false, false }

func setNativeMaximized(fyne.Window, bool) (bool, error) { return false, nil }
