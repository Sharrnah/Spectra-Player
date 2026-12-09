package main

import (
	"fmt"

	"example.local/spectra-player/internal/playbackvolume"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

func newVolumeControl(prefs fyne.Preferences, title, videoTitle string, setGain, setVideoGain func(float64)) (fyne.CanvasObject, *widget.Slider, func(bool)) {
	type profile struct {
		key, title    string
		gain, maximum float64
		apply         func(float64)
	}
	audio := profile{"volume", title, playbackvolume.Clamp(prefs.FloatWithFallback("volume", playbackvolume.Default)), playbackvolume.Max, setGain}
	video := profile{"video-volume", videoTitle, playbackvolume.ClampVideo(prefs.FloatWithFallback("video-volume", audio.gain)), playbackvolume.MaxVideo, setVideoGain}
	audio.apply(audio.gain)
	video.apply(video.gain)

	current := &audio
	slider := widget.NewSlider(0, current.maximum)
	slider.Step = 0.01
	slider.SetValue(current.gain)
	percent := func(gain float64) string { return fmt.Sprintf("%.0f%%", gain*100) }
	label := widget.NewLabel(title)
	value := widget.NewLabel(percent(playbackvolume.MaxVideo))
	value.Alignment = fyne.TextAlignTrailing
	valueSlot := container.NewGridWrap(value.MinSize(), value)
	value.SetText(percent(current.gain))
	switching := false
	slider.OnChanged = func(gain float64) {
		if !switching {
			current.gain = gain
			current.apply(gain)
		}
		value.SetText(percent(gain))
	}
	slider.OnChangeEnded = func(gain float64) {
		if !switching {
			prefs.SetFloat(current.key, gain)
		}
	}
	setVideoMode := func(active bool) {
		next := &audio
		if active {
			next = &video
		}
		if current == next {
			return
		}
		current = next
		switching = true
		slider.Max = next.maximum
		slider.SetValue(next.gain)
		slider.Refresh()
		switching = false
		label.SetText(next.title)
	}
	return container.NewHBox(label,
		container.NewGridWrap(fyne.NewSize(96, slider.MinSize().Height), slider),
		valueSlot,
	), slider, setVideoMode
}
