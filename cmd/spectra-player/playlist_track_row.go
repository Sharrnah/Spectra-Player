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
	owner   *playlistsUI
	label   *widget.Label
	binding playlistTrackBinding
	pressed playlistTrackBinding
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
	}
}

func (*playlistTrackRow) MouseUp(*desktop.MouseEvent) {}

func (r *playlistTrackRow) Tapped(event *fyne.PointEvent) { r.activate(event, false) }
func (r *playlistTrackRow) DoubleTapped(event *fyne.PointEvent) {
	r.activate(event, true)
}

func (r *playlistTrackRow) activate(event *fyne.PointEvent, play bool) {
	p, binding := r.owner, r.binding
	stalePress := r.pressed.path != "" && r.pressed != binding
	r.pressed = playlistTrackBinding{}
	if stalePress || binding.path == "" || binding.name != p.selected ||
		!p.validTrack(binding.index) || p.selectedTracks[binding.index] != binding.path ||
		!rowTapMatches(r, event) {
		return
	}
	focusListRow(p.details, binding.index)
	if play {
		p.playFrom(binding.index)
	}
}
