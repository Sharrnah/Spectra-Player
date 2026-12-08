package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestVolumeSliderBoostAndPreference(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("volume")
	t.Cleanup(win.Close)
	prefs := a.Preferences()
	prefs.SetFloat("volume", .64)
	var gain float64
	view, slider := newVolumeControl(prefs, "Volume", func(next float64) { gain = next })
	win.SetContent(view)
	win.Resize(fyne.NewSize(340, 90))
	win.Show()
	if gain != .64 || slider.Value != .64 {
		t.Fatalf("old volume preference changed: %v / %v", gain, slider.Value)
	}
	size := slider.Size()
	test.TapAt(slider, fyne.NewPos(size.Width-1, size.Height/2))
	if gain != 1.5 || prefs.Float("volume") != 1.5 {
		t.Fatalf("maximum gain/volume preference = %v / %v", gain, prefs.Float("volume"))
	}
}
