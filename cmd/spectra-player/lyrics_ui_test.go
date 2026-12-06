package main

import (
	"testing"

	"example.local/spectra-player/internal/lyrics"
	"fyne.io/fyne/v2/test"
)

func TestLyricsPreviewIsOptionalAndSkipsTimedBlanks(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	l := newLyricsUI(nil, func(s string) string { return s }, nil, nil, a.Preferences())
	l.overlay = true
	l.doc.Lines = []lyrics.Line{{Text: "One"}, {Text: "Two"}, {Text: "  "}, {Text: ""}, {Text: "Three"}, {Text: " "}}
	var current, next string
	l.caption = func(text, preview string) { current, next = text, preview }
	assert := func(wantCurrent, wantNext string) {
		t.Helper()
		l.publishCaption()
		if current != wantCurrent || next != wantNext {
			t.Fatalf("caption = (%q, %q); want (%q, %q)", current, next, wantCurrent, wantNext)
		}
	}
	assert("", "")
	l.active = 0
	assert("One", "")
	l.setPreview(true)
	if !a.Preferences().Bool("lyrics-overlay-next") {
		t.Fatal("preview opt-in not persisted")
	}
	assert("One", "Two")
	l.active = 1
	assert("Two", "Three")
	l.active = 2
	assert("", "Three")
	l.active = 3
	assert("", "Three")
	l.setPreview(false)
	assert("", "")
	l.setPreview(true)
	l.active = 4
	assert("Three", "")
	l.active = 5
	assert("", "")
	l.overlay = false
	assert("", "")
}
