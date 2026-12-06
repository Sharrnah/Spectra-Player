package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// errorDialogs owns the active copyable error on a window. Other overlays
// keep their own keyboard behavior.
type errorDialogs struct {
	window fyne.Window
	tr     func(string) string
	active *errorDialog
}

func (d *errorDialogs) show(message string) {
	if d.active != nil {
		d.active.Hide()
	}
	popup := showErrorDialog(d.window, d.tr, message)
	d.active = popup
	popup.SetOnClosed(func() {
		if d.active == popup {
			d.active = nil
		}
	})
}

// Focused buttons handle Escape themselves. This handles keys after the
// user clicks the message body or another non-focusable part of the dialog.
func (d *errorDialogs) handleKey(e *fyne.KeyEvent) bool {
	popup := d.active
	if popup == nil || d.window.Canvas().Overlays().Top() != popup.overlay {
		return false
	}
	if e.Name == fyne.KeyEscape {
		popup.Hide()
	}
	return true
}

type errorDialog struct {
	*dialog.CustomDialog
	overlay fyne.CanvasObject
}

type errorDialogButton struct {
	widget.Button
	dismiss func()
}

func newErrorDialogButton(text string, action, dismiss func()) *errorDialogButton {
	b := &errorDialogButton{
		Button:  widget.Button{Text: text, OnTapped: action},
		dismiss: dismiss,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *errorDialogButton) TypedKey(event *fyne.KeyEvent) {
	switch event.Name {
	case fyne.KeyEscape:
		b.dismiss()
	case fyne.KeyReturn, fyne.KeyEnter:
		b.Tapped(nil)
	default:
		b.Button.TypedKey(event)
	}
}

// Keep the body wider than a wrapped label's minimum but still leave
// room for the dialog's padding. Extra-long messages scroll vertically.
func errorBodyWidth(canvasWidth, naturalWidth float32) float32 {
	const minBody, maxBody = 240, 560
	width := min(max(naturalWidth, minBody), maxBody)
	if canvasWidth > 0 {
		width = min(width, canvasWidth*0.78)
	}
	return width
}

func showErrorDialog(parent fyne.Window, tr func(string) string, message string) *errorDialog {
	view := parent.Canvas()
	size := view.Size()
	label := widget.NewLabel(message)
	label.Wrapping = fyne.TextWrapWord

	var naturalWidth float32
	for line := range strings.SplitSeq(message, "\n") {
		naturalWidth = max(naturalWidth, fyne.MeasureText(line, theme.TextSize(), label.TextStyle).Width)
	}
	width := errorBodyWidth(size.Width, naturalWidth+2*theme.InnerPadding())
	// Instantiate the renderer before measuring the wrapped label.
	minimum := label.MinSize()
	label.Resize(fyne.NewSize(width, minimum.Height))
	height := label.MinSize().Height
	if size.Height > 0 {
		height = min(height, size.Height*0.45)
	}

	body := container.NewVScroll(label)
	body.SetMinSize(fyne.NewSize(width, height))
	popup := &errorDialog{CustomDialog: dialog.NewCustomWithoutButtons(tr("Fehler"), body, parent)}
	closeButton := newErrorDialogButton(tr("Schließen"), popup.Hide, popup.Hide)
	closeButton.Importance = widget.HighImportance
	copyButton := newErrorDialogButton(tr("Fehlertext kopieren"), nil, popup.Hide)
	copyButton.OnTapped = func() {
		fyne.CurrentApp().Clipboard().SetContent(message)
		copyButton.SetText(tr("Kopiert"))
	}
	popup.SetButtons([]fyne.CanvasObject{copyButton, closeButton})
	popup.Show()
	popup.overlay = view.Overlays().Top()
	view.Focus(closeButton)
	return popup
}
