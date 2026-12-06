package main

import (
	"fmt"
	"image/color"

	"example.local/spectra-player/internal/player"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Fyne's list recycles rows, so the handlers use the current binding, not the
// index from when the widget was created.
type queueRow struct {
	widget.BaseWidget
	queue              *queueUI
	index              int
	revision           uint64
	name, number       *widget.Label
	icon               *widget.Icon
	content            *fyne.Container
	selection          *canvas.Rectangle
	primary, secondary *queueRowPress
}

type queueRowPress struct {
	index    int
	revision uint64
	modifier fyne.KeyModifier
	selected bool
}

var (
	_ fyne.Tappable          = (*queueRow)(nil)
	_ fyne.DoubleTappable    = (*queueRow)(nil)
	_ fyne.SecondaryTappable = (*queueRow)(nil)
	_ desktop.Mouseable      = (*queueRow)(nil)
	_ fyne.Draggable         = (*queueGrip)(nil)
	_ desktop.Cursorable     = (*queueGrip)(nil)
)

type queueMarker uint8

const (
	queueNumber queueMarker = iota
	queuePlaying
	queuePaused
)

func playbackMarker(state player.Snapshot) queueMarker {
	if state.Path == "" || state.Finished {
		return queueNumber
	}
	if state.Playing {
		return queuePlaying
	}
	return queuePaused
}

func newQueueRow(q *queueUI) *queueRow {
	row := &queueRow{queue: q, index: -1, name: widget.NewLabel(q.locale.T("Titel")), number: widget.NewLabel("000")}
	row.name.Truncation = fyne.TextTruncateEllipsis
	row.number.Alignment = fyne.TextAlignCenter
	row.icon = widget.NewIcon(theme.MediaPlayIcon())
	row.icon.Hide()
	// Keep the two markers in the same centered slot without shifting titles.
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(row.number.MinSize())
	marker := container.NewStack(spacer, row.number, container.NewCenter(row.icon))
	grip := &queueGrip{row: row}
	grip.ExtendBaseWidget(grip)
	row.selection = canvas.NewRectangle(color.Transparent)
	row.selection.Hide()
	row.content = container.NewStack(row.selection, container.NewBorder(nil, nil, container.NewHBox(grip, marker), nil, row.name))
	row.ExtendBaseWidget(row)
	return row
}

func (r *queueRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.content)
}

func (r *queueRow) bind(index int) {
	r.index, r.revision = index, r.queue.revision
	r.name.SetText(r.queue.trackLabel(r.queue.data.Tracks[index]))
	paintTrackSelection(r.selection, r.queue.list.isSelected(index))
	marker := queueNumber
	if r.queue.data.Current == index {
		marker = r.queue.marker
	}
	if marker == queueNumber {
		r.number.SetText(fmt.Sprintf("%02d", index+1))
		r.number.Show()
		r.icon.Hide()
		return
	}
	if marker == queuePlaying {
		r.icon.SetResource(theme.MediaPlayIcon())
	} else {
		r.icon.SetResource(theme.MediaPauseIcon())
	}
	r.number.Hide()
	r.icon.Show()
}

func (r *queueRow) MouseDown(event *desktop.MouseEvent) {
	press := &queueRowPress{index: r.index, revision: r.revision, modifier: event.Modifier}
	switch event.Button {
	case desktop.MouseButtonPrimary:
		r.primary = press
	case desktop.MouseButtonSecondary:
		r.secondary = press
	}
}

// Select on release, before Fyne resolves single vs. double tap.
func (r *queueRow) MouseUp(event *desktop.MouseEvent) {
	press := r.primary
	if event.Button == desktop.MouseButtonPrimary && press != nil && !press.selected && r.containsTap(&event.PointEvent, press) {
		press.selected = true
		r.queue.list.click(r.index, press.modifier)
	}
}

func (r *queueRow) Tapped(event *fyne.PointEvent) { r.activate(event, false) }

func (r *queueRow) DoubleTapped(event *fyne.PointEvent) { r.activate(event, true) }

func (r *queueRow) activate(event *fyne.PointEvent, play bool) {
	press := r.primary
	r.primary = nil
	if !r.containsTap(event, press) {
		return
	}
	index := r.index
	var mod fyne.KeyModifier
	if press != nil {
		mod = press.modifier
	}
	if press == nil || !press.selected {
		r.queue.list.click(index, mod)
	}
	if play && mod == 0 {
		r.queue.play(index)
	}
}

func (r *queueRow) TappedSecondary(event *fyne.PointEvent) {
	press := r.secondary
	r.secondary = nil
	if !r.containsTap(event, press) {
		return
	}
	q, index := r.queue, r.index
	q.list.context(index)
	menu := fyne.NewMenu(q.locale.T("Warteschlange"), q.rowMenuItems(index)...)
	widget.ShowPopUpMenuAtPosition(menu, q.window.Canvas(), event.AbsolutePosition)
}

// Fyne can move or recycle the list row before it dispatches the click;
// reject clicks on a different occurrence even if it has the same path.
func (r *queueRow) containsTap(event *fyne.PointEvent, press *queueRowPress) bool {
	return r.index >= 0 && r.index < len(r.queue.data.Tracks) && r.revision == r.queue.revision &&
		(press == nil || press.index == r.index && press.revision == r.revision) && rowTapMatches(r, event)
}

type queueGrip struct {
	widget.BaseWidget
	row  *queueRow
	drag *queueDrag
}

type queueDrag struct {
	source      int
	rev         uint64
	destination int
}

func (g *queueGrip) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(widget.NewIcon(theme.MenuIcon()))
}

func (g *queueGrip) Cursor() desktop.Cursor { return desktop.VResizeCursor }

func (g *queueGrip) Dragged(event *fyne.DragEvent) {
	r := g.row
	q := r.queue
	if g.drag == nil {
		g.drag = &queueDrag{source: r.index, rev: q.revision}
	}

	list := q.list
	pos := event.AbsolutePosition.Subtract(fyne.CurrentApp().Driver().AbsolutePositionForObject(list))
	// The List uses uniform row heights and its theme padding between rows.
	pitch := r.Size().Height + list.Theme().Size(theme.SizeNamePadding)
	g.drag.destination = queueDropIndex(pos, list.Size(), list.GetScrollOffset(), pitch, len(q.data.Tracks))
}

func (g *queueGrip) DragEnd() {
	d := g.drag
	g.drag = nil
	if q := g.row.queue; d != nil && q.revision == d.rev {
		q.move(d.source, d.destination)
	}
}

func queueDropIndex(pos fyne.Position, bounds fyne.Size, offset, pitch float32, count int) int {
	if pitch <= 0 || count == 0 || pos.X < 0 || pos.X >= bounds.Width || pos.Y < 0 || pos.Y >= bounds.Height {
		return -1
	}
	row := int((pos.Y + offset) / pitch)
	// Allow dropping into the empty area below a short list to move to the end.
	return min(row, count-1)
}

func (q *queueUI) move(from, to int) {
	if !q.data.Move(from, to) {
		return
	}
	q.list.Select(to)
	q.list.Highlight(to)
	q.sync()
}
