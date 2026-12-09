package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestClassifyDropPackFoldersAndUnchangedMediaImport(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "Effects Pack ä")
	wrapper := filepath.Join(folder, "Unpacked")
	music := filepath.Join(dir, "Music.zip")
	for _, path := range []string{wrapper, music} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(wrapper, "pack.JSON"), `{"name":"Sample","effects":[{"name":"Glow","shader":"Spectra/Glow"}]}`)
	write(filepath.Join(music, "metadata.json"), `{"name":"Album","effects":[]}`)
	song := filepath.Join(dir, "Song.mp3")
	zip := filepath.Join(dir, "Winterlicht.ZIP")
	write(song, "")
	write(zip, "")
	remote := storage.NewURI("https://example.test/remote.zip")
	asURIs := func(paths ...string) []fyne.URI {
		uris := []fyne.URI{nil, remote}
		for _, path := range paths {
			uris = append(uris, storage.NewFileURI(path))
		}
		return uris
	}

	pack, media := classifyDrop(asURIs(music, folder, song, zip))
	if !slices.Equal(pack, []string{folder, zip}) || !slices.Equal(media, []string{music, song}) {
		t.Fatalf("mixed drop: pack %q, media %q", pack, media)
	}
	pack, media = classifyDrop(asURIs(zip, folder, music))
	if !slices.Equal(pack, []string{zip, folder}) || !slices.Equal(media, []string{music}) {
		t.Fatalf("ZIP first: pack %q, media %q", pack, media)
	}
	pack, media = classifyDrop(asURIs(music, song))
	if len(pack) != 0 || !slices.Equal(media, []string{music, song}) {
		t.Fatalf("media-only drop: pack %q, media %q", pack, media)
	}
}

func dropFixture(t *testing.T) (*queueUI, string) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("drop test")
	engine := player.New()
	t.Cleanup(engine.Close)
	q := newTestQueue(win, a.Preferences(), engine, engine.Load, nil, i18n.New(i18n.English))
	playing, err := filepath.Abs(filepath.Join("..", "..", "internal", "player", "testdata", "Orbit-Test.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Load(playing); err != nil {
		t.Fatal(err)
	}
	q.data.Tracks = []string{"history.mp3", playing, "upcoming.mp3"}
	q.data.Current = 1
	win.SetContent(q.panel())
	return q, playing
}

func dropCopy(t *testing.T, name, source string) string {
	t.Helper()
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func applyDropForTest(q *queueUI, dropped ...string) {
	files := make([]fyne.URI, 0, len(dropped))
	for _, path := range dropped {
		files = append(files, storage.NewFileURI(path))
	}
	_, inputs := classifyDrop(files)
	q.applyInput(scanQueueInput(inputs, q.prefs.Bool(recursiveKey)), queueImportFromDrop)
}

func TestDropMediaStartsFirstPlayableBeforeUpcoming(t *testing.T) {
	q, playing := dropFixture(t)
	broken := filepath.Join(t.TempDir(), "broken.mp3")
	if err := os.WriteFile(broken, []byte("not an MP3"), 0600); err != nil {
		t.Fatal(err)
	}
	first := dropCopy(t, "first.mp3", playing)
	second := dropCopy(t, "second.mp3", playing)
	// Close the active fixture before Windows tries to remove its temp file.
	t.Cleanup(q.engine.Close)
	applyDropForTest(q, broken, first, second, first)
	want := []string{"history.mp3", playing, broken, first, second, "upcoming.mp3"}
	if !slices.Equal(q.data.Tracks, want) || q.data.Current != 3 || q.data.Next(false) != 4 {
		t.Fatalf("tracks %q, current %d", q.data.Tracks, q.data.Current)
	}
	if state := q.engine.Snapshot(); state.Path != first || !state.Playing {
		t.Fatalf("first playable drop was not started: %+v", state)
	}
	if q.window.Canvas().Overlays().Top() != nil {
		t.Fatal("broken leading file blocked playback")
	}
}

func TestDropVideoTakesOverAudio(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_VIDEO with app-local video decoders for this fixture")
	}
	q, playing := dropFixture(t)
	video := dropCopy(t, filepath.Base(path), path)
	t.Cleanup(q.engine.Close)
	applyDropForTest(q, video)
	if state := q.engine.Snapshot(); state.Path != video || state.Video == nil || !state.Playing {
		t.Fatalf("dropped video was not started: %+v", state)
	}
	if !slices.Equal(q.data.Tracks, []string{"history.mp3", playing, video, "upcoming.mp3"}) || q.data.Current != 2 {
		t.Fatalf("old queue wasn't preserved: %q, current %d", q.data.Tracks, q.data.Current)
	}
}

func TestDropFolderAndPlaylistKeepPlayback(t *testing.T) {
	q, playing := dropFixture(t)
	folder := t.TempDir()
	folderTrack := filepath.Join(folder, "folder.mp3")
	if err := os.WriteFile(folderTrack, nil, 0600); err != nil {
		t.Fatal(err)
	}
	listFolder := t.TempDir()
	listTrack := filepath.Join(listFolder, "list.mp3")
	if err := os.WriteFile(listTrack, nil, 0600); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(listFolder, "album.m3u")
	if err := os.WriteFile(list, []byte("list.mp3\n"), 0600); err != nil {
		t.Fatal(err)
	}

	applyDropForTest(q, folder, list)
	want := []string{"history.mp3", playing, "upcoming.mp3", folderTrack, listTrack}
	if !slices.Equal(q.data.Tracks, want) || q.data.Current != 1 || q.engine.Snapshot().Path != playing {
		t.Fatalf("bulk drop interrupted playback: %q, current %d", q.data.Tracks, q.data.Current)
	}
}
