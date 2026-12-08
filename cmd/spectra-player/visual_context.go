package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// The image and draggable lyrics keep their own left-click and drag behavior.
// This single hover target covers both the artwork and its corner control.
type visualContext struct {
	widget.BaseWidget
	content     fyne.CanvasObject
	show        func(fyne.Position)
	onKey       func(*fyne.KeyEvent)
	onDoubleTap func()
	corner      *visualCorner
	hovered     bool
	focused     bool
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

func (v *visualContext) DoubleTapped(*fyne.PointEvent) {
	if v.onDoubleTap != nil {
		v.onDoubleTap()
	}
}

func (v *visualContext) updateCorner() {
	if v.corner == nil {
		return
	}
	show := v.hovered || v.focused
	if show == v.corner.face.Visible() {
		return
	}
	if show {
		v.corner.face.Show()
		// Container.Show only changes visibility; the corner itself remains
		// visible and is registered with the canvas even before the face is.
		canvas.Refresh(v.corner)
	} else {
		v.corner.face.Hide()
	}
}

func (v *visualContext) MouseIn(*desktop.MouseEvent) {
	v.hovered = true
	v.updateCorner()
}
func (*visualContext) MouseMoved(*desktop.MouseEvent) {}
func (v *visualContext) MouseOut() {
	v.hovered = false
	v.updateCorner()
}

func (v *visualContext) FocusGained() {
	v.focused = true
	v.updateCorner()
}
func (v *visualContext) FocusLost() {
	v.focused = false
	v.updateCorner()
}
func (*visualContext) TypedRune(rune) {}
func (v *visualContext) TypedKey(event *fyne.KeyEvent) {
	if v.corner != nil && (event.Name == fyne.KeyReturn || event.Name == fyne.KeyEnter || event.Name == fyne.KeySpace) {
		v.corner.open()
	} else if v.onKey != nil {
		v.onKey(event)
	}
}

// The corner is a child of the shader's hover target, not a second hover
// target. Entering it does not count as leaving the shader surface. Only its
// face is hidden so the overlay layout stays in place when it first appears.
type visualCorner struct {
	widget.BaseWidget
	face *fyne.Container
	open func()
}

func (v *visualCorner) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(v.face)
}

func (v *visualCorner) Tapped(*fyne.PointEvent) {
	if v.face.Visible() {
		v.open()
	}
}

func (v *visualCorner) Cursor() desktop.Cursor {
	if v.face.Visible() {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

// Pointer hover reveals the menu button, while Tab can reveal and open it
// without a mouse. Secondary tap opens the same menu directly.
func newVisualControls(window fyne.Window, content fyne.CanvasObject, menu func() *fyne.Menu) *visualContext {
	c := window.Canvas()
	back := canvas.NewRectangle(color.NRGBA{R: 8, G: 9, B: 16, A: 210})
	back.CornerRadius = theme.Padding() * 2
	icon := widget.NewIcon(theme.MoreHorizontalIcon())
	face := container.NewStack(back, container.NewPadded(icon))
	corner := &visualCorner{face: face}
	corner.ExtendBaseWidget(corner)
	corner.open = func() {
		popup := widget.NewPopUpMenu(menu(), c)
		popup.ShowAtRelativePosition(fyne.NewPos(corner.Size().Width-popup.MinSize().Width, corner.Size().Height), corner)
	}
	face.Hide()
	header := container.NewHBox(layout.NewSpacer(), container.NewPadded(corner))
	overlay := container.NewBorder(header, nil, nil, nil)
	surface := newVisualContext(container.NewStack(content, overlay), func(pos fyne.Position) {
		widget.ShowPopUpMenuAtPosition(menu(), c, pos)
	})
	surface.corner = corner
	return surface
}

func visualMenuHeading(label string, canvasWidth float32) string {
	// Pack and effect names come from external manifests, so they cannot set
	// an unbounded minimum width for the menu.
	return truncatePackPart(label, min(320, max(0, canvasWidth-80)), false, func(value string) float32 {
		return fyne.MeasureText(value, theme.TextSize(), fyne.TextStyle{}).Width
	})
}
