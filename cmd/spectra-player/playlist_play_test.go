package main

import (
	"errors"
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestPlaylistTrackSelectionAndRecycledRow(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Playlist")
	loc := i18n.New(i18n.German)
	var loaded []string
	q := newTestQueue(w, a.Preferences(), player.New(), func(path string) error {
		loaded = append(loaded, path)
		return nil
	}, nil, loc)
	q.panel()
	p := newSavedLists(w, q, loc.T)
	tracks := []string{"a.flac", "b.flac", "a.flac", "c.flac"}
	if err := p.data.Save("First", tracks); err != nil {
		t.Fatal(err)
	}
	if err := p.data.Save("Other", []string{"x.flac"}); err != nil {
		t.Fatal(err)
	}
	w.SetContent(p.panel())
	w.Resize(fyne.NewSize(800, 600))
	p.list.Select(0)
	row := newPlaylistTrackRow(p)
	w.SetContent(row)
	row.bind(1)
	test.Tap(row)
	if p.playButton.Text != "Ab hier" || p.selectedTrack != 1 || len(loaded) != 0 {
		t.Fatalf("single selection: %q, selected=%d, loaded=%v", p.playButton.Text, p.selectedTrack, loaded)
	}
	row.pressed = row.binding // The GUI recycled the row after MouseDown.
	row.bind(2)
	test.DoubleTap(row)
	if len(loaded) != 0 {
		t.Fatal("stale tap accidentally started playback")
	}
	test.DoubleTap(row)
	if !slices.Equal(loaded, []string{"a.flac"}) || !slices.Equal(q.data.Tracks, tracks) || q.data.Current != 2 || q.data.Next(false) != 3 {
		t.Fatalf("wrong occurrence: loaded=%v, data=%+v", loaded, q.data)
	}
	p.list.Select(1)
	if p.selectedTrack != -1 || p.playButton.Text != "Abspielen" {
		t.Fatal("playlist change did not reset the row selection")
	}
}

func TestPlaylistLoadFailurePreservesQueue(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Queue")
	failure := errors.New("track unavailable")
	q := newTestQueue(w, a.Preferences(), player.New(), func(path string) error {
		if path != "missing.flac" {
			t.Errorf("attempted %q instead of the selected path", path)
		}
		return failure
	}, nil, i18n.New(i18n.German))
	q.data.Append([]string{"existing.flac", "next.flac"})
	q.data.Activate(0, false)
	w.SetContent(q.panel())
	q.list.Select(0)
	q.sync()
	raw, revision := q.prefs.String(queueKey), q.revision
	if err := q.startPlaylist([]string{"playable.flac", "missing.flac"}, 1); !errors.Is(err, failure) {
		t.Fatalf("load error: %v", err)
	}
	if q.prefs.String(queueKey) != raw || q.revision != revision || q.selected != 0 || q.data.Current != 0 ||
		!slices.Equal(q.data.Tracks, []string{"existing.flac", "next.flac"}) {
		t.Fatalf("failed load changed queue %+v", q.data)
	}
}

func TestPlaylistUnreadableTrackReportsInline(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Playlist")
	loc := i18n.New(i18n.German)
	q := newTestQueue(w, a.Preferences(), player.New(), func(string) error {
		return errors.New("unable to open")
	}, nil, loc)
	q.panel()
	p := newSavedLists(w, q, loc.T)
	if err := p.data.Save("Favourites", []string{"subdir/missing.flac"}); err != nil {
		t.Fatal(err)
	}
	w.SetContent(p.panel())
	p.list.Select(0)
	p.playSelected()
	if p.status.Text != "Datei nicht abspielbar: missing.flac" || !p.status.Visible() ||
		w.Canvas().Overlays().Top() != nil || len(q.data.Tracks) != 0 {
		t.Fatalf("failure status = %q, queue=%v", p.status.Text, q.data.Tracks)
	}
}
