package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestWindowSizeRestoredAndFullscreenIgnored(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	prefs := a.Preferences()
	window := a.NewWindow("one")
	window.SetContent(widget.NewLabel("demo"))
	fallback := fyne.NewSize(800, 450)
	geometry := restoreWindowSize(window, prefs, "geometry", fallback)
	if got := window.Canvas().Size(); got != fallback {
		t.Fatalf("default canvas = %v", got)
	}
	changed := fyne.NewSize(996, 571)
	window.Resize(changed)
	geometry.fullScreen(window, true)
	window.Resize(fyne.NewSize(1920, 1080))
	geometry.save(window)
	window.Close()

	other := a.NewWindow("two")
	other.SetContent(widget.NewLabel("demo"))
	restoreWindowSize(other, prefs, "geometry", fallback)
	if got := other.Canvas().Size(); got != changed {
		t.Fatalf("windowed size was not restored: got %v want %v", got, changed)
	}
	prefs.SetString("geometry", `{"Width":999999,"Height":7}`)
	restoreWindowSize(other, prefs, "geometry", fallback)
	if got := other.Canvas().Size(); got != fallback {
		t.Fatalf("invalid size did not use fallback: %v", got)
	}
}
