package main

import (
	"fmt"

	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
)

// Name the destination after the picture that will actually open.
func visualWindowItems(showingVideo bool, tr func(string) string, ctrl fyne.KeyModifier, open, fullscreen func()) (*fyne.MenuItem, *fyne.MenuItem) {
	windowLabel, fullscreenLabel := "Visuals-Fenster öffnen", "Visuals im Vollbild öffnen"
	if showingVideo {
		windowLabel, fullscreenLabel = "Video in separatem Fenster öffnen", "Video im Vollbild öffnen"
	}
	if useWindowMaximize {
		fullscreenLabel = "Visuals maximiert öffnen"
		if showingVideo {
			fullscreenLabel = "Video maximiert öffnen"
		}
	}
	return command(tr(windowLabel), fyne.KeyF, ctrl|fyne.KeyModifierShift, open),
		fyne.NewMenuItem(tr(fullscreenLabel), func() { fyne.Do(fullscreen) })
}

// Only show controls for the active picture. Video sound tracks remain
// available even when the user has switched the picture back to shaders.
func visualPlaybackItems(base []*fyne.MenuItem, hasVideo, showingVideo bool, tr func(string) string,
	toggle func(), audio, subtitle func() *fyne.MenuItem, effects func() []*fyne.MenuItem,
) []*fyne.MenuItem {
	if hasVideo {
		label := "Zum Videobild wechseln"
		if showingVideo {
			label = "Zum Shader wechseln"
		}
		base = append(base, fyne.NewMenuItem(tr(label), toggle))
		if item := audio(); item != nil {
			base = append(base, item)
		}
		if showingVideo {
			if item := subtitle(); item != nil {
				base = append(base, item)
			}
			return base
		}
	}
	return append(append(base, fyne.NewMenuItemSeparator()), effects()...)
}

func audioTrackMenu(tracks []videomedia.AudioTrack, current int, tr func(string) string, choose func(int)) *fyne.MenuItem {
	if len(tracks) < 2 {
		return nil
	}
	items := make([]*fyne.MenuItem, 0, len(tracks))
	labels := make([]string, len(tracks))
	counts := make(map[string]int, len(tracks))
	for i, track := range tracks {
		labels[i] = videoTrackLabel(track.Title, track.Language, fmt.Sprintf(tr("Spur %d"), i+1))
		counts[labels[i]]++
	}
	for i, track := range tracks {
		label := labels[i]
		if counts[label] > 1 {
			label += " · " + fmt.Sprintf(tr("Spur %d"), i+1)
		}
		item := fyne.NewMenuItem(label, func() { choose(track.Index) })
		item.Checked = track.Index == current
		items = append(items, item)
	}
	label := tr("Tonspur")
	menu := fyne.NewMenuItem(label, nil)
	menu.ChildMenu = fyne.NewMenu(label, items...)
	return menu
}
