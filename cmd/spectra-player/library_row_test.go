package main

import (
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
)

func TestLibraryRowPlaysClickedTrackOnly(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("library")
	var loaded []string
	q := newTestQueue(win, a.Preferences(), player.New(), func(path string) error {
		loaded = append(loaded, path)
		return nil
	}, nil, i18n.Localizer{})
	q.panel()
	l := newLibrary(win, q, t.TempDir(), func(text string) string { return text })
	raw := []medialib.Track{{Path: "alpha.mp3", Title: "Alpha"}, {Path: "beta.mp3", Title: "Beta"}}
	l.searchIndex = medialib.NewSearchIndex(raw)
	win.SetContent(l.panel())
	win.Resize(fyne.NewSize(680, 600))

	row := newLibraryRow(l)
	win.SetContent(row)
	row.bind(0, l.filtered[0])
	test.Tap(row)
	if l.selection != 0 || len(loaded) != 0 || len(q.data.Tracks) != 0 {
		t.Fatalf("single tap began playback or changed queue: %d / %v / %v", l.selection, loaded, q.data.Tracks)
	}
	// Recycle the same row for another result, while an earlier press is
	// pending. It must not play the newly bound result.
	row.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	row.bind(1, l.filtered[1])
	test.DoubleTap(row)
	if len(loaded) != 0 {
		t.Fatalf("stale tap played %v", loaded)
	}
	row.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	test.DoubleTap(row)
	if l.selection != 1 || !slices.Equal(loaded, []string{"beta.mp3"}) || !slices.Equal(q.data.Tracks, []string{"beta.mp3"}) {
		t.Fatalf("double tap selected=%d, loaded=%v, queue=%v", l.selection, loaded, q.data.Tracks)
	}
	test.DoubleTap(row)
	if !slices.Equal(q.data.Tracks, []string{"beta.mp3"}) {
		t.Fatalf("double tap duplicated library track: %v", q.data.Tracks)
	}
}

func TestLibraryMenuSavesCapturedTrackWithoutChangingQueue(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("library")
	q := newTestQueue(win, a.Preferences(), player.New(), func(path string) error {
		t.Errorf("adding to a saved playlist started playback of %q", path)
		return nil
	}, nil, i18n.Localizer{})
	q.panel()
	q.data.Append([]string{"live.mp3"})
	q.data.Activate(0, false)
	q.sync()
	tr := func(text string) string { return text }
	l := newLibrary(win, q, t.TempDir(), tr)
	l.searchIndex = medialib.NewSearchIndex([]medialib.Track{
		{Path: "alpha.mp3", Title: "Alpha"}, {Path: "beta.mp3", Title: "Beta"},
	})
	win.SetContent(l.panel())
	p := newSavedLists(win, q, tr)
	if err := p.data.Save("Favourites", []string{"existing.mp3"}); err != nil {
		t.Fatal(err)
	}
	p.panel()
	l.playlistItems = func(paths []string) []*fyne.MenuItem { return p.addTrackItems(paths, l.setStatus) }

	menu := l.trackMenu(l.filtered[1])
	add := menu.Items[len(menu.Items)-1].ChildMenu
	if add == nil || add.Items[0].Label != "Neue Playlist …" || add.Items[len(add.Items)-1].Label != "Favourites" {
		t.Fatalf("unexpected playlist menu: %+v", add)
	}

	l.search.SetText("Alpha") // Don't use a later search result or selection.
	appendTrack := add.Items[len(add.Items)-1].Action
	appendTrack()
	appendTrack()
	reloaded := newSavedLists(win, q, tr)
	got, ok := reloaded.data.Tracks("Favourites")
	if !ok || !slices.Equal(got, []string{"existing.mp3", "beta.mp3"}) {
		t.Fatalf("playlist was not saved once at its end: %v", got)
	}
	if !slices.Equal(q.data.Tracks, []string{"live.mp3"}) || q.data.Current != 0 {
		t.Fatalf("live queue changed: %v, index %d", q.data.Tracks, q.data.Current)
	}
	if l.message.Text != "Bereits in „Favourites“ enthalten." {
		t.Fatalf("wrong duplicate feedback: %q", l.message.Text)
	}
}

func TestLibraryBulkActionsCaptureSelectionAndNeverDelete(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("library")
	q := newTestQueue(win, a.Preferences(), player.New(), func(path string) error {
		t.Errorf("bulk add unexpectedly loaded %q", path)
		return nil
	}, nil, i18n.Localizer{})
	q.panel()
	tr := func(text string) string { return text }
	l := newLibrary(win, q, t.TempDir(), tr)
	l.searchIndex = medialib.NewSearchIndex([]medialib.Track{
		{Path: "alpha.mp3", Title: "Alpha"}, {Path: "beta.mp3", Title: "Beta"}, {Path: "gamma.mp3", Title: "Gamma"},
	})
	win.SetContent(l.panel())
	win.Resize(fyne.NewSize(680, 600))
	p := newSavedLists(win, q, tr)
	if err := p.data.Save("Favourites", []string{"old.mp3", "alpha.mp3"}); err != nil {
		t.Fatal(err)
	}
	p.panel()
	l.playlistItems = func(paths []string) []*fyne.MenuItem { return p.addTrackItems(paths, l.setStatus) }

	for i, mod := range []fyne.KeyModifier{0, fyne.KeyModifierControl} {
		index := i * 2
		row := newLibraryRow(l)
		row.bind(index, l.filtered[index])
		win.SetContent(row)
		pos := fyne.NewPos(1, 1)
		event := &desktop.MouseEvent{
			PointEvent: fyne.PointEvent{
				Position: pos, AbsolutePosition: a.Driver().AbsolutePositionForObject(row).Add(pos),
			},
			Button: desktop.MouseButtonPrimary, Modifier: mod,
		}
		row.MouseDown(event)
		row.MouseUp(event)
		if !l.list.isSelected(index) {
			t.Fatalf("row %d not selected on release", index)
		}
		row.Tapped(&event.PointEvent)
		if !l.list.isSelected(index) {
			t.Fatalf("deferred tap toggled row %d off", index)
		}
	}

	win.SetContent(l.content)
	win.Canvas().Focus(l.list)
	l.list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if len(l.filtered) != 3 || !slices.Equal(l.list.indices(), []int{0, 2}) {
		t.Fatal("Delete changed the library")
	}
	menu := l.trackMenu(l.filtered[2])
	l.search.SetText("Beta")
	menu.Items[1].Action()
	if !slices.Equal(q.data.Tracks, []string{"alpha.mp3", "gamma.mp3"}) {
		t.Fatalf("queue = %v", q.data.Tracks)
	}
	add := menu.Items[len(menu.Items)-1].ChildMenu
	add.Items[len(add.Items)-1].Action()
	tracks, _ := p.data.Tracks("Favourites")
	if !slices.Equal(tracks, []string{"old.mp3", "alpha.mp3", "gamma.mp3"}) {
		t.Fatalf("playlist = %v", tracks)
	}
}
