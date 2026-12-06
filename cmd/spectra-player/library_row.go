package main

import (
	"strings"

	"example.local/spectra-player/internal/medialib"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Library rows are recycled by Fyne. Bind a path as well as an index, so a
// delayed click doesn't play the track now occupying an old search result.
type libraryRow struct {
	widget.BaseWidget
	library *libraryUI
	label   *widget.Label
	index   int
	path    string

	pressedPath  string
	pressedIndex int
}

var (
	_ fyne.Tappable          = (*libraryRow)(nil)
	_ fyne.DoubleTappable    = (*libraryRow)(nil)
	_ fyne.SecondaryTappable = (*libraryRow)(nil)
	_ desktop.Mouseable      = (*libraryRow)(nil)
)

func newLibraryRow(l *libraryUI) *libraryRow {
	r := &libraryRow{library: l, label: widget.NewLabel(""), index: -1, pressedIndex: -1}
	r.label.Truncation = fyne.TextTruncateEllipsis
	r.ExtendBaseWidget(r)
	return r
}

func (r *libraryRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.label)
}

func (r *libraryRow) bind(index int, track medialib.Track) {
	r.index, r.path = index, track.Path
	parts := []string{track.Title}
	for _, part := range []string{track.Artist, track.Album} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	r.label.SetText(strings.Join(parts, " · "))
}

func (r *libraryRow) MouseDown(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary {
		r.pressedIndex, r.pressedPath = r.index, r.path
	}
}

func (*libraryRow) MouseUp(*desktop.MouseEvent) {}

func (r *libraryRow) Tapped(event *fyne.PointEvent)       { r.activate(event, false) }
func (r *libraryRow) DoubleTapped(event *fyne.PointEvent) { r.activate(event, true) }

func (r *libraryRow) activate(event *fyne.PointEvent, play bool) {
	index, path := r.index, r.path
	stalePress := r.pressedIndex >= 0 && (r.pressedIndex != index || r.pressedPath != path)
	r.pressedIndex, r.pressedPath = -1, ""
	l := r.library
	if stalePress || path == "" || index < 0 || index >= len(l.filtered) ||
		l.filtered[index].Path != path || !rowTapMatches(r, event) {
		return
	}
	track := l.filtered[index]
	focusListRow(l.list, index)
	if play {
		l.add([]medialib.Track{track}, true)
	}
}

func (r *libraryRow) TappedSecondary(event *fyne.PointEvent) {
	l := r.library
	i := r.index
	if r.path == "" || i < 0 || i >= len(l.filtered) ||
		l.filtered[i].Path != r.path || !rowTapMatches(r, event) {
		return
	}
	track := l.filtered[i]
	focusListRow(l.list, i)
	popup := widget.NewPopUpMenu(l.trackMenu(track), l.win.Canvas())
	popup.ShowAtPosition(event.AbsolutePosition)
}
