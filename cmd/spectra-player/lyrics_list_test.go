package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestLyricListWrapsAndPreservesEmptyRows(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	list := newLyricList()
	long := strings.Repeat("Long lyric with all its words intact. ", 5) + "\nSecond timed voice."
	clicks := 0
	row := newLyricRow("0:14", long, func() { clicks++ })
	silent := newLyricRow("0:17", "", func() {})
	list.setLines([]*lyricRow{row, silent})
	list.view.Resize(fyne.NewSize(310, 170))
	tall := row.Size().Height
	if tall <= 2*silent.Size().Height || row.words.Text != long || silent.words.Text != "" {
		t.Fatalf("wrapped/empty row was lost: long height %.0f, short %.0f", tall, silent.Size().Height)
	}
	list.view.Resize(fyne.NewSize(625, 170))
	if row.Size().Height >= tall {
		t.Fatal("text did not reflow to use the wider panel")
	}
	list.mark(0)
	if !row.background.Visible() || silent.background.Visible() {
		t.Fatal("wrong line was highlighted")
	}
	test.Tap(row)
	if clicks != 1 {
		t.Fatal("line click no longer seeks")
	}
	list.mark(1)
	if row.background.Visible() || !silent.background.Visible() {
		t.Fatal("highlight did not follow")
	}
}
