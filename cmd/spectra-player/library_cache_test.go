package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.json")
	if _, err := readCatalog(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing cache: %v", err)
	}
	if _, err := readCatalog(dir); err == nil {
		t.Fatal("directory accepted as cache")
	}
	if err := os.WriteFile(path, []byte(`{"Tracks":[{"Path":"/music/song.flac","Title":"Song"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := readCatalog(path)
	if err != nil || len(got.Tracks) != 1 || got.Tracks[0].Title != "Song" {
		t.Fatalf("got %+v (%v)", got, err)
	}
	if err := os.WriteFile(path, []byte(`{"Tracks":[{"Title":"Song"},`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = readCatalog(path)
	if err == nil || len(got.Tracks) != 0 {
		t.Fatalf("partial cache accepted: %+v (%v)", got, err)
	}
}
