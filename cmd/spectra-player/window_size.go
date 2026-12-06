package main

import (
	"encoding/json"

	"fyne.io/fyne/v2"
)

type windowGeometry struct {
	prefs fyne.Preferences
	key   string
}

func restoreWindowSize(window fyne.Window, prefs fyne.Preferences, key string, fallback fyne.Size) windowGeometry {
	geometry := windowGeometry{prefs: prefs, key: key}
	size := fallback
	var saved fyne.Size
	if json.Unmarshal([]byte(prefs.String(key)), &saved) == nil && validWindowSize(saved) {
		size = saved
	}
	window.Resize(size)
	return geometry
}

// Ignore minimized/invalid sizes and corrupt preferences that could open an
// unusably large window. Sizes are Fyne logical units, not screen pixels.
func validWindowSize(size fyne.Size) bool {
	return size.Width >= 100 && size.Height >= 100 && size.Width <= 16384 && size.Height <= 16384
}

func (g windowGeometry) save(window fyne.Window) {
	if window.FullScreen() {
		return
	}
	if size := window.Canvas().Size(); validWindowSize(size) {
		data, err := json.Marshal(size)
		if err == nil && string(data) != g.prefs.String(g.key) {
			g.prefs.SetString(g.key, string(data))
		}
	}
}

func (g windowGeometry) fullScreen(window fyne.Window, full bool) {
	if full && !window.FullScreen() {
		g.save(window)
	}
	window.SetFullScreen(full)
}
