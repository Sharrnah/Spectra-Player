package main

import (
	"fmt"

	"example.local/spectra-player/internal/nativevisual"
	"fyne.io/fyne/v2"
)

const qualityPreference = "visuals-render-height"

func preferredQuality(prefs fyne.Preferences) nativevisual.Quality {
	return nativevisual.Quality(prefs.Int(qualityPreference)).Validated()
}

type qualitySelector struct {
	item   *fyne.MenuItem
	choose func(nativevisual.Quality)
}

func qualityMenu(window fyne.Window, prefs fyne.Preferences, tr func(string) string, set func(nativevisual.Quality)) qualitySelector {
	label := tr("Shader-Auflösung")
	child := fyne.NewMenu(label)
	parent := fyne.NewMenuItem(label, nil)
	parent.ChildMenu = child
	qualities := []nativevisual.Quality{nativevisual.Standard, nativevisual.HD, nativevisual.FullHD, nativevisual.QHD}
	choose := func(selected nativevisual.Quality) {
		prefs.SetInt(qualityPreference, int(selected))
		for i, item := range child.Items {
			item.Checked = qualities[i] == selected
		}
		set(selected)
		window.MainMenu().Refresh()
	}
	for _, q := range qualities {
		text := fmt.Sprintf("%d × %d", int(q)*16/9, q)
		if q == nativevisual.Standard {
			text = fmt.Sprintf(tr("%s (Standard)"), text)
		}
		item := fyne.NewMenuItem(text, func() { choose(q) })
		item.Checked = q == preferredQuality(prefs)
		child.Items = append(child.Items, item)
	}
	return qualitySelector{parent, choose}
}
