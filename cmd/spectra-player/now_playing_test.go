package main

import (
	"testing"

	"example.local/spectra-player/internal/medialib"
	"fyne.io/fyne/v2/test"
)

func TestNowPlayingPresentation(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow(playerWindowTitle)
	view := newNowPlaying("Drop a file")
	view.setWindowTitle = win.SetTitle
	if view.title.Text != "Drop a file" {
		t.Fatal("wrong empty state")
	}
	view.apply("filename.mp3")
	if view.title.Text != "filename.mp3" || win.Title() != "filename.mp3 · Spectra Player" {
		t.Fatal("untagged track has no usable fallback")
	}
	view.tags = medialib.Track{Title: " Tagged name ", Artist: " Artist ", Album: " Album "}
	view.apply("filename.mp3")
	if view.title.Text != "Tagged name · Artist · Album" || win.Title() != "Tagged name · Spectra Player" {
		t.Fatalf("wrong display tags: %q", view.title.Text)
	}
	for _, tags := range []medialib.Track{{Artist: "Artist"}, {Album: "Artist"}} {
		if got := trackDetails(tags); got != "Artist" {
			t.Fatalf("missing field left separator in %q", got)
		}
	}
	view.tags = medialib.Track{}
	view.apply("")
	if view.title.Text != "Drop a file" || win.Title() != playerWindowTitle {
		t.Fatal("metadata carried over to the empty state")
	}
}
