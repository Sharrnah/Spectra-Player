package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/savedlists"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestPlaylistDraftMoveAndRemove(t *testing.T) {
	initial := []string{"alpha.mp3", "beta.mp3", "gamma.mp3", "alpha.mp3"}
	draft := newPlaylistDraft(initial)
	if draft.dirty() || draft.move(0, -1) || draft.move(2, 2) || draft.remove(9) {
		t.Fatal("an invalid change modified the draft")
	}
	if !draft.move(0, 2) || !slices.Equal(draft.tracks, []string{"beta.mp3", "gamma.mp3", "alpha.mp3", "alpha.mp3"}) {
		t.Fatalf("move down: %+v", draft.tracks)
	}
	if !draft.move(2, 0) || draft.dirty() {
		t.Fatal("restoring the original order is not a pending change")
	}
	if !draft.remove(0) || !slices.Equal(draft.tracks, []string{"beta.mp3", "gamma.mp3", "alpha.mp3"}) {
		t.Fatalf("removed selected occurrence: %+v", draft.tracks)
	}
	if !slices.Equal(initial, []string{"alpha.mp3", "beta.mp3", "gamma.mp3", "alpha.mp3"}) {
		t.Fatalf("mutated caller tracks %+v", initial)
	}
}

func TestPlaylistEditorDropsCommitIndependently(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	win := app.NewWindow("Playlist editing")
	locale := i18n.New(i18n.German)
	q := newTestQueue(win, app.Preferences(), player.New(), func(string) error {
		t.Error("an edit attempted to start playback")
		return nil
	}, nil, locale)
	q.panel()
	q.data.Append([]string{"currently-queued.mp3"})
	q.data.Activate(0, false)
	p := newSavedLists(win, q, locale.T)
	if err := p.data.Save("Favourites", nil); err != nil {
		t.Fatal(err)
	}
	win.SetContent(p.panel())
	win.Resize(fyne.NewSize(800, 600))
	p.list.Select(0)
	if p.acceptDropped(nil) {
		t.Fatal("closed editor should not consume player drops")
	}
	p.editSelectedTracks()
	e := p.editor
	if e == nil || !e.save.Disabled() {
		t.Fatal("editor missing or untouched draft save enabled")
	}
	dir := t.TempDir()
	audio := filepath.Join(dir, "good.flac")
	invalid := filepath.Join(dir, "not-audio.zip")
	for _, path := range []string{audio, invalid} {
		if err := os.WriteFile(path, []byte("file test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !p.acceptDropped([]fyne.URI{storage.NewFileURI(audio), storage.NewFileURI(invalid)}) {
		t.Fatal("open editor did not consume drop")
	}
	if !slices.Equal(e.draft.tracks, []string{audio}) || e.save.Disabled() {
		t.Fatalf("draft = %+v, save disabled %v", e.draft.tracks, e.save.Disabled())
	}
	if tracks, _ := p.data.Tracks("Favourites"); len(tracks) != 0 {
		t.Fatalf("pending draft escaped into the saved list: %+v", tracks)
	}
	test.Tap(e.save)
	if p.editor != nil {
		t.Fatal("save left editor active")
	}
	if !slices.Equal(q.data.Tracks, []string{"currently-queued.mp3"}) || q.data.Current != 0 {
		t.Fatalf("editing changed queue: %+v", q.data)
	}
	var persisted savedlists.Library
	if err := json.Unmarshal([]byte(app.Preferences().String(savedListKey)), &persisted); err != nil {
		t.Fatal(err)
	}
	if tracks, _ := persisted.Tracks("Favourites"); !slices.Equal(tracks, []string{audio}) {
		t.Fatalf("persisted = %+v", tracks)
	}

	p.editSelectedTracks()
	e = p.editor
	e.add([]string{"never-saved.ogg"}, 0)
	e.modal.Hide() // Forced modal dismissal must still never commit a dirty draft.
	if p.editor != nil {
		t.Fatal("dismissed modal still consumes drops")
	}
	if tracks, _ := p.data.Tracks("Favourites"); !slices.Equal(tracks, []string{audio}) {
		t.Fatalf("cancel changed playlist: %+v", tracks)
	}
}
