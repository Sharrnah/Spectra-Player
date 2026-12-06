package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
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
