package main

import (
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// A scroll can move the widget between the physical click and Fyne's
// delayed single/double click dispatch.
func rowTapMatches(row fyne.CanvasObject, event *fyne.PointEvent) bool {
	origin := fyne.CurrentApp().Driver().AbsolutePositionForObject(row)
	delta := origin.Add(event.Position).Subtract(event.AbsolutePosition)
	return math.Abs(float64(delta.X)) < 0.1 && math.Abs(float64(delta.Y)) < 0.1
}

type focusableList interface {
	fyne.CanvasObject
	fyne.Focusable
	Highlight(widget.ListItemID)
	Select(widget.ListItemID)
}

func focusListRow(list focusableList, index int) {
	if canvas := fyne.CurrentApp().Driver().CanvasForObject(list); canvas != nil {
		canvas.Focus(list)
	}
	list.Highlight(index)
	list.Select(index)
}
