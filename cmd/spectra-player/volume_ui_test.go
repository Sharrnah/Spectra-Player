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
	view, slider, _ := newVolumeControl(prefs, "Volume", "Video volume", func(next float64) { gain = next }, func(float64) {})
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

func TestVideoVolumeUsesSeparateSliderRangeAndPreference(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("volume")
	t.Cleanup(win.Close)
	prefs := a.Preferences()
	prefs.SetFloat("volume", .64)
	var gain, videoGain float64
	view, slider, setVideoMode := newVolumeControl(prefs, "Volume", "Video volume", func(next float64) { gain = next }, func(next float64) { videoGain = next })
	win.SetContent(view)
	win.Resize(fyne.NewSize(340, 90))
	win.Show()
	if videoGain != .64 {
		t.Fatalf("new video preference should inherit prior volume, got %v", videoGain)
	}
	setVideoMode(true)
	if slider.Value != .64 || slider.Max != 4 {
		t.Fatalf("initial video volume and range = %v / %v", slider.Value, slider.Max)
	}
	size := slider.Size()
	test.TapAt(slider, fyne.NewPos(size.Width-1, size.Height/2))
	if videoGain != 4 || prefs.Float("video-volume") != 4 || gain != .64 || prefs.Float("volume") != .64 {
		t.Fatalf("video slider contaminated music preference: video %v/%v, music %v/%v", videoGain, prefs.Float("video-volume"), gain, prefs.Float("volume"))
	}
	setVideoMode(false)
	if slider.Value != .64 || slider.Max != 1.5 {
		t.Fatalf("return to music volume and range = %v / %v", slider.Value, slider.Max)
	}
	setVideoMode(true)
	if slider.Value != 4 || slider.Max != 4 {
		t.Fatalf("video volume and range not restored = %v / %v", slider.Value, slider.Max)
	}
}
