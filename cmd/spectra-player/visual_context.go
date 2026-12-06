package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// The image and draggable lyrics keep their own left-click and drag behavior.
// The parent supplies a standard native context menu on secondary tap.
type visualContext struct {
	widget.BaseWidget
	content fyne.CanvasObject
	show    func(fyne.Position)
}

func newVisualContext(content fyne.CanvasObject, show func(fyne.Position)) *visualContext {
	v := &visualContext{content: content, show: show}
	v.ExtendBaseWidget(v)
	return v
}

func (v *visualContext) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(v.content)
}

func (v *visualContext) TappedSecondary(event *fyne.PointEvent) {
	v.show(event.AbsolutePosition)
}

// The same menu is available from the corner button and from a secondary tap
// on the visual. A native Fyne button is focusable and supplies hover feedback.
func newVisualControls(window fyne.Window, content fyne.CanvasObject, menu func() *fyne.Menu) fyne.CanvasObject {
	c := window.Canvas()
	surface := newVisualContext(content, func(pos fyne.Position) {
		widget.ShowPopUpMenuAtPosition(menu(), c, pos)
	})
	button := widget.NewButtonWithIcon("", theme.MoreHorizontalIcon(), nil)
	button.Importance = widget.LowImportance
	button.OnTapped = func() {
		popup := widget.NewPopUpMenu(menu(), c)
		popup.ShowAtRelativePosition(fyne.NewPos(button.Size().Width-popup.MinSize().Width, button.Size().Height), button)
	}
	back := canvas.NewRectangle(color.NRGBA{R: 8, G: 9, B: 16, A: 210})
	back.CornerRadius = theme.Padding() * 2
	corner := container.NewPadded(container.NewStack(back, button))
	header := container.NewHBox(layout.NewSpacer(), corner)
	return container.NewStack(surface, container.NewBorder(header, nil, nil, nil))
}

func visualMenuHeading(label string, canvasWidth float32) string {
	// Pack and effect names come from external manifests, so they cannot set
	// an unbounded minimum width for the menu.
	return truncatePackPart(label, min(320, max(0, canvasWidth-80)), false, func(value string) float32 {
		return fyne.MeasureText(value, theme.TextSize(), fyne.TextStyle{}).Width
	})
}
