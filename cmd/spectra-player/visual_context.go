package main

import (
	"fyne.io/fyne/v2"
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
