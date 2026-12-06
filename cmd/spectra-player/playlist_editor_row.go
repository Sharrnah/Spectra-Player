package main

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

type playlistEditorRow struct {
	widget.BaseWidget
	editor     *playlistEditor
	index      int
	revision   uint64
	press      *playlistEditorPress
	label      *widget.Label
	background *canvas.Rectangle
}

type playlistEditorPress struct {
	index    int
	revision uint64
	modifier fyne.KeyModifier
}

func newPlaylistEditorRow(editor *playlistEditor) *playlistEditorRow {
	r := &playlistEditorRow{editor: editor, index: -1, label: sidebarLabel(editor.owner.tr("Titel"), false)}
	r.background = canvas.NewRectangle(color.Transparent)
	r.background.Hide()
	r.ExtendBaseWidget(r)
	return r
}

func (r *playlistEditorRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.background, r.label))
}

func (r *playlistEditorRow) bind(i int) {
	e := r.editor
	if !e.draft.valid(i) {
		r.index = -1
		return
	}
	r.index, r.revision = i, e.revision
	r.label.SetText(strconv.Itoa(i+1) + "  " + e.owner.queue.trackLabel(e.draft.tracks[i]))
	paintTrackSelection(r.background, e.list.isSelected(i))
}

func (r *playlistEditorRow) MouseDown(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary {
		r.press = &playlistEditorPress{index: r.index, revision: r.revision, modifier: event.Modifier}
	}
}

func (*playlistEditorRow) MouseUp(*desktop.MouseEvent) {}

func (r *playlistEditorRow) Tapped(event *fyne.PointEvent) {
	press := r.press
	r.press = nil
	if !r.validTap(event) {
		return
	}
	var mod fyne.KeyModifier
	if press != nil {
		if press.index != r.index || press.revision != r.revision {
			return
		}
		mod = press.modifier
	}
	r.editor.list.click(r.index, mod)
}

func (r *playlistEditorRow) TappedSecondary(event *fyne.PointEvent) {
	e := r.editor
	if !r.validTap(event) {
		return
	}
	e.list.context(r.index)
	revision, indices := e.revision, e.list.indices()
	menu := fyne.NewMenu("", fyne.NewMenuItem(e.owner.tr("Entfernen"), func() {
		if e.active() && e.revision == revision {
			e.removeTracks(indices)
		}
	}))
	widget.ShowPopUpMenuAtPosition(menu, e.owner.win.Canvas(), event.AbsolutePosition)
}

func (r *playlistEditorRow) validTap(event *fyne.PointEvent) bool {
	e := r.editor
	return e.active() && e.revision == r.revision && e.draft.valid(r.index) && rowTapMatches(r, event)
}
