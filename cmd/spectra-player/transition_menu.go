package main

import (
	"example.local/spectra-player/internal/nativevisual"
	"fyne.io/fyne/v2"
)

const transitionPreference = "visuals-transition"

var transitionOptions = []struct {
	id, title string
	style     nativevisual.Transition
}{
	{"dissolve", "Weich überblenden", nativevisual.Dissolve},
	{"black", "Über Schwarz", nativevisual.DipToBlack},
	{"wipe", "Weiche Wischblende", nativevisual.SoftWipe},
	{"cut", "Direkter Schnitt", nativevisual.Cut},
	{"random", "Zufällig", nativevisual.Random},
}

func preferredTransition(prefs fyne.Preferences) nativevisual.Transition {
	saved := prefs.StringWithFallback(transitionPreference, "random")
	for _, opt := range transitionOptions {
		if opt.id == saved {
			return opt.style
		}
	}
	return nativevisual.Dissolve
}

func transitionMenu(window fyne.Window, prefs fyne.Preferences, tr func(string) string, set func(nativevisual.Transition)) *fyne.MenuItem {
	label := tr("Übergang")
	child := fyne.NewMenu(label)
	selected := preferredTransition(prefs)
	for i, opt := range transitionOptions {
		item := fyne.NewMenuItem(tr(opt.title), func() {
			prefs.SetString(transitionPreference, opt.id)
			set(opt.style)
			for j, other := range child.Items {
				other.Checked = i == j
			}
			window.MainMenu().Refresh()
		})
		item.Checked = opt.style == selected
		child.Items = append(child.Items, item)
	}
	parent := fyne.NewMenuItem(label, nil)
	parent.ChildMenu = child
	return parent
}
