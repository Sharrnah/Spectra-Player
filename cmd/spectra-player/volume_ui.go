package main

import (
	"fmt"

	"example.local/spectra-player/internal/playbackvolume"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

func newVolumeControl(prefs fyne.Preferences, title string, setGain func(float64)) (fyne.CanvasObject, *widget.Slider) {
	slider := widget.NewSlider(0, playbackvolume.Max)
	slider.Step = 0.01
	slider.SetValue(playbackvolume.Clamp(prefs.FloatWithFallback("volume", playbackvolume.Default)))
	percent := func(gain float64) string { return fmt.Sprintf("%.0f%%", gain*100) }
	value := widget.NewLabel(percent(playbackvolume.Max))
	value.Alignment = fyne.TextAlignTrailing
	valueSlot := container.NewGridWrap(value.MinSize(), value)
	slider.OnChanged = func(gain float64) {
		setGain(gain)
		value.SetText(percent(gain))
	}
	slider.OnChanged(slider.Value)
	slider.OnChangeEnded = func(gain float64) { prefs.SetFloat("volume", gain) }
	return container.NewHBox(widget.NewLabel(title),
		container.NewGridWrap(fyne.NewSize(96, slider.MinSize().Height), slider),
		valueSlot,
	), slider
}
