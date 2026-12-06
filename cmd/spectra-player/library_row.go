package main

import (
	"image/color"
	"strings"

	"example.local/spectra-player/internal/medialib"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Library rows are recycled by Fyne. Bind a path as well as an index, so a
// delayed click doesn't play the track now occupying an old search result.
type libraryRow struct {
	widget.BaseWidget
	library           *libraryUI
	label             *widget.Label
	selection         *canvas.Rectangle
	index             int
	path              string
	pressedPath       string
	pressedIndex      int
	modifier          fyne.KeyModifier
	selectedOnRelease bool
}

var (
	_ fyne.Tappable          = (*libraryRow)(nil)
	_ fyne.DoubleTappable    = (*libraryRow)(nil)
	_ fyne.SecondaryTappable = (*libraryRow)(nil)
	_ desktop.Mouseable      = (*libraryRow)(nil)
)

func newLibraryRow(l *libraryUI) *libraryRow {
	r := &libraryRow{library: l, label: widget.NewLabel(""), selection: canvas.NewRectangle(color.Transparent), index: -1, pressedIndex: -1}
	r.selection.Hide()
	r.label.Truncation = fyne.TextTruncateEllipsis
	r.ExtendBaseWidget(r)
	return r
}

func (r *libraryRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.selection, r.label))
}

func (r *libraryRow) bind(index int, track medialib.Track) {
	r.index, r.path = index, track.Path
	paintTrackSelection(r.selection, r.library.list.isSelected(index))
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
		r.modifier, r.selectedOnRelease = event.Modifier, false
	}
}

func (r *libraryRow) MouseUp(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary && r.pressedIndex >= 0 && !r.selectedOnRelease &&
		r.matchesPress() && r.validTap(&event.PointEvent) {
		r.selectedOnRelease = true
		r.library.list.click(r.index, r.modifier)
	}
}

func (r *libraryRow) Tapped(event *fyne.PointEvent)       { r.activate(event, false) }
func (r *libraryRow) DoubleTapped(event *fyne.PointEvent) { r.activate(event, true) }

func (r *libraryRow) matchesPress() bool {
	return r.pressedIndex < 0 || (r.pressedIndex == r.index && r.pressedPath == r.path)
}

func (r *libraryRow) validTap(event *fyne.PointEvent) bool {
	return r.path != "" && r.index >= 0 && r.index < len(r.library.filtered) &&
		r.library.filtered[r.index].Path == r.path && rowTapMatches(r, event)
}

func (r *libraryRow) activate(event *fyne.PointEvent, play bool) {
	matchesPress, mod, selected := r.matchesPress(), r.modifier, r.selectedOnRelease
	r.pressedIndex, r.pressedPath, r.modifier, r.selectedOnRelease = -1, "", 0, false
	if !matchesPress || !r.validTap(event) {
		return
	}
	l := r.library
	if !selected {
		l.list.click(r.index, mod)
	}
	if play && mod == 0 {
		l.add([]medialib.Track{l.filtered[r.index]}, true)
	}
}

func (r *libraryRow) TappedSecondary(event *fyne.PointEvent) {
	if !r.validTap(event) {
		return
	}
	l := r.library
	l.list.context(r.index)
	popup := widget.NewPopUpMenu(l.trackMenu(l.filtered[r.index]), l.win.Canvas())
	popup.ShowAtPosition(event.AbsolutePosition)
}
