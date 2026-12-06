package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// newUtilityPopup is for transient selections and settings applied immediately.
// Fyne dismisses a non-modal popup on a backdrop click. Forms and confirmations
// deliberately use the normal modal dialog so work cannot be lost accidentally.
func newUtilityPopup(win fyne.Window, title, closeLabel string, body fyne.CanvasObject) *widget.PopUp {
	var popup *widget.PopUp
	closeButton := widget.NewButton(closeLabel, func() { popup.Hide() })
	closeButton.Importance = widget.LowImportance
	heading := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	content := container.NewPadded(container.NewBorder(
		heading, container.NewCenter(closeButton), nil, nil, body,
	))
	popup = widget.NewPopUp(content, win.Canvas())
	return popup
}

type dismissibleEntry struct {
	widget.Entry
	dismiss func()
}

func newDismissibleEntry() *dismissibleEntry {
	e := &dismissibleEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *dismissibleEntry) TypedKey(event *fyne.KeyEvent) {
	if event.Name == fyne.KeyEscape && e.dismiss != nil {
		e.dismiss()
		return
	}
	e.Entry.TypedKey(event)
}
