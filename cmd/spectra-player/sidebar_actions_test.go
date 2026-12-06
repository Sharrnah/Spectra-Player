package main

import (
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func findMenuEntry(t *testing.T, items []*fyne.MenuItem, title string) *fyne.MenuItem {
	t.Helper()
	for _, item := range items {
		if item.Label == title {
			return item
		}
	}
	t.Fatalf("no menu entry %q", title)
	return nil
}

func TestSidebarQueueActionsReflectSelection(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), func(string) error { return nil }, nil, i18n.New(i18n.German))
	w.SetContent(q.panel())
	if !findMenuEntry(t, q.queueMenuItems(), "Abspielen").Disabled || !findMenuEntry(t, q.queueMenuItems(), "M3U speichern").Disabled {
		t.Fatal("empty queue exposes an unavailable action")
	}
	toggle := findMenuEntry(t, q.addMenuItems(), "Unterordner einbeziehen")
	toggle.Action()
	if !findMenuEntry(t, q.addMenuItems(), "Unterordner einbeziehen").Checked {
		t.Fatal("folder recursion preference was not saved")
	}
	q.appendTracks([]string{"alpha.mp3", "beta.mp3"}, false)
	q.list.Select(1)
	items := q.queueMenuItems()
	if findMenuEntry(t, items, "Abspielen").Disabled || !findMenuEntry(t, items, "Nach unten verschieben").Disabled {
		t.Fatal("selection actions did not update")
	}
	findMenuEntry(t, items, "Nach oben verschieben").Action()
	if !slices.Equal(q.data.Tracks, []string{"beta.mp3", "alpha.mp3"}) {
		t.Fatalf("queue order = %v", q.data.Tracks)
	}
}

func TestSidebarLibraryMenuKeepsSortAndBatchActions(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("library")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.New(i18n.German))
	q.panel()
	l := newLibrary(w, q, t.TempDir(), i18n.New(i18n.German).T)
	l.data = medialib.Catalog{Tracks: []medialib.Track{{Path: "alpha.mp3", Title: "Zephyr"}, {Path: "beta.mp3", Title: "Alfa"}}}
	l.searchIndex = medialib.NewSearchIndex(l.data.Tracks)
	w.SetContent(l.panel())
	options := l.optionItems()
	choice := findMenuEntry(t, findMenuEntry(t, options, "Sortieren nach").ChildMenu.Items, "Titel")
	choice.Action()
	if l.order != medialib.OrderTitle {
		t.Fatal("library sort option not applied")
	}
	findMenuEntry(t, l.optionItems(), "Gefundene Titel zur Warteschlange").Action()
	if !slices.Equal(q.data.Tracks, []string{"beta.mp3", "alpha.mp3"}) {
		t.Fatalf("queued matches = %v", q.data.Tracks)
	}
}

func TestSidebarSavedPlaylistActionsReflectSelection(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("playlists")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.New(i18n.German))
	q.panel()
	p := newSavedLists(w, q, i18n.New(i18n.German).T)
	if err := p.data.Save("Favourites", []string{"alpha.mp3"}); err != nil {
		t.Fatal(err)
	}
	w.SetContent(p.panel())
	if !p.addButton.Disabled() || !p.editMenu.Disabled() {
		t.Fatal("playlist actions are enabled without a selected list")
	}
	p.list.Select(0)
	if p.addButton.Disabled() || p.playButton.Disabled() || p.editMenu.Disabled() {
		t.Fatal("playlist actions not enabled by selection")
	}
	if !findMenuEntry(t, p.editItems(), "Mit Warteschlange aktualisieren").Disabled {
		t.Fatal("updating from an empty queue is enabled")
	}
	test.Tap(p.addButton)
	if !slices.Equal(q.data.Tracks, []string{"alpha.mp3"}) {
		t.Fatalf("queued tracks = %v", q.data.Tracks)
	}
	if findMenuEntry(t, p.editItems(), "Mit Warteschlange aktualisieren").Disabled {
		t.Fatal("updating from populated queue is disabled")
	}
}
