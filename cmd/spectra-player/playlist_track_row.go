package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

type playlistTrackBinding struct {
	name, path string
	index      int
}

type playlistTrackRow struct {
	widget.BaseWidget
	owner             *playlistsUI
	label             *widget.Label
	binding           playlistTrackBinding
	pressed           playlistTrackBinding
	selectedOnRelease bool
}

var (
	_ fyne.Tappable       = (*playlistTrackRow)(nil)
	_ fyne.DoubleTappable = (*playlistTrackRow)(nil)
	_ desktop.Mouseable   = (*playlistTrackRow)(nil)
)

func newPlaylistTrackRow(owner *playlistsUI) *playlistTrackRow {
	row := &playlistTrackRow{owner: owner, label: sidebarLabel("", false)}
	row.ExtendBaseWidget(row)
	return row
}

func (r *playlistTrackRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.label)
}

func (r *playlistTrackRow) bind(index int) {
	p := r.owner
	if !p.validTrack(index) {
		r.binding = playlistTrackBinding{}
		r.label.SetText("")
		return
	}
	path := p.selectedTracks[index]
	r.binding = playlistTrackBinding{p.selected, path, index}
	r.label.SetText(p.queue.trackLabel(path))
}

func (r *playlistTrackRow) MouseDown(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary {
		r.pressed = r.binding
		r.selectedOnRelease = false
	}
}

func (r *playlistTrackRow) MouseUp(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary && r.pressed.path != "" && !r.selectedOnRelease && r.validTap(&event.PointEvent) {
		r.selectedOnRelease = true
		focusListRow(r.owner.details, r.binding.index)
	}
}

func (r *playlistTrackRow) Tapped(event *fyne.PointEvent) { r.activate(event, false) }
func (r *playlistTrackRow) DoubleTapped(event *fyne.PointEvent) {
	r.activate(event, true)
}

func (r *playlistTrackRow) validTap(event *fyne.PointEvent) bool {
	p, binding := r.owner, r.binding
	return (r.pressed.path == "" || r.pressed == binding) && binding.path != "" &&
		binding.name == p.selected && p.validTrack(binding.index) &&
		p.selectedTracks[binding.index] == binding.path && rowTapMatches(r, event)
}

func (r *playlistTrackRow) activate(event *fyne.PointEvent, play bool) {
	valid, selected := r.validTap(event), r.selectedOnRelease
	r.pressed, r.selectedOnRelease = playlistTrackBinding{}, false
	if !valid {
		return
	}
	if !selected {
		focusListRow(r.owner.details, r.binding.index)
	}
	if play {
		r.owner.playFrom(r.binding.index)
	}
}
