package main

import (
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const lyricPlacementPref = "lyrics-overlay-position"

func defaultLyricAnchor() fyne.Position { return fyne.NewPos(.5, 1) }

func loadLyricAnchor(prefs fyne.Preferences) fyne.Position {
	point := prefs.FloatList(lyricPlacementPref)
	if len(point) != 2 || math.IsNaN(point[0]) || math.IsNaN(point[1]) {
		return defaultLyricAnchor()
	}
	return fyne.NewPos(clampAnchor(float32(point[0])), clampAnchor(float32(point[1])))
}

func clampAnchor(value float32) float32 { return min(1, max(0, value)) }

type lyricCaption struct {
	wrapper *fyne.Container
	label   *widget.Label
	next    *widget.Label
	layout  *lyricCaptionLayout
	movable *lyricCaptionPanel
}

type lyricCaptionTheme struct{ fyne.Theme }

func (t lyricCaptionTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if name == theme.ColorNameDisabled {
		// Lower emphasis than the active line, still readable on a bright shader.
		return color.NRGBA{R: 202, G: 208, B: 220, A: 255}
	}
	return t.Theme.Color(name, variant)
}

func newLyricCaption() *lyricCaption {
	label := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	label.Wrapping = fyne.TextWrapWord
	label.SizeName = theme.SizeNameSubHeadingText
	label.Hide()
	next := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	next.Wrapping, next.Importance = fyne.TextWrapWord, widget.LowImportance
	next.Hide()
	// Captions are always light on dark, independent of the player's theme.
	captionTheme := lyricCaptionTheme{Theme: theme.DarkTheme()}
	lettering := container.NewThemeOverride(container.NewVBox(label, next), captionTheme)
	backdrop := canvas.NewRectangle(color.NRGBA{R: 8, G: 10, B: 18, A: 180})
	backdrop.CornerRadius = 8
	panel := &lyricCaptionPanel{view: container.NewClip(container.NewStack(backdrop, lettering))}
	panel.ExtendBaseWidget(panel)
	layout := &lyricCaptionLayout{caption: label, next: next, theme: captionTheme, anchor: defaultLyricAnchor()}
	wrapper := container.New(layout, panel)
	wrapper.Hide()
	return &lyricCaption{wrapper: wrapper, label: label, next: next, layout: layout, movable: panel}
}

func (c *lyricCaption) setText(text, next string) {
	text, next = strings.TrimSpace(text), strings.TrimSpace(next)
	if c.label.Text == text && c.next.Text == next {
		return
	}
	c.label.SetText(text)
	if text == "" {
		c.label.Hide()
	} else {
		c.label.Show()
	}
	c.next.SetText(next)
	if next == "" {
		c.next.Hide()
	} else {
		c.next.Show()
	}
	c.update()
}

func (c *lyricCaption) setAspect(aspect float32) {
	if c.layout.aspect == aspect {
		return
	}
	c.layout.aspect = aspect
	c.update()
}

func (c *lyricCaption) setAnchor(anchor fyne.Position) {
	if c.layout.anchor == anchor {
		return
	}
	c.layout.anchor = anchor
	if c.wrapper.Visible() {
		c.layout.place(c.movable)
	}
}

func (c *lyricCaption) update() {
	if c.layout.aspect <= 0 || (!c.label.Visible() && !c.next.Visible()) {
		c.wrapper.Hide()
		return
	}
	c.wrapper.Show()
	c.wrapper.Refresh()
}

type lyricCaptionPanel struct {
	widget.BaseWidget
	view *container.Clip
	move func(fyne.Delta)
	end  func()
}

func (p *lyricCaptionPanel) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(p.view)
}

func (p *lyricCaptionPanel) Cursor() desktop.Cursor {
	if p.move != nil {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

func (p *lyricCaptionPanel) Dragged(event *fyne.DragEvent) {
	if p.move != nil {
		p.move(event.Dragged)
	}
}

func (p *lyricCaptionPanel) DragEnd() {
	if p.end != nil {
		p.end()
	}
}

// The frame uses ImageFillContain; place subtitles inside the fitted picture,
// not at the bottom of the enclosing canvas (which can include letterboxing).
type lyricCaptionLayout struct {
	caption, next *widget.Label
	theme         fyne.Theme
	aspect        float32
	anchor        fyne.Position
	travel        fyne.Size
	origin        fyne.Position
}

func (*lyricCaptionLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

func (l *lyricCaptionLayout) anchorAfterDrag(delta fyne.Delta) fyne.Position {
	next := l.anchor
	if l.travel.Width > 0 {
		next.X = clampAnchor(next.X + delta.DX/l.travel.Width)
	}
	if l.travel.Height > 0 {
		next.Y = clampAnchor(next.Y + delta.DY/l.travel.Height)
	}
	return next
}

func (l *lyricCaptionLayout) Layout(objects []fyne.CanvasObject, bounds fyne.Size) {
	if l.aspect <= 0 || bounds.Width <= 0 || bounds.Height <= 0 || (!l.caption.Visible() && !l.next.Visible()) {
		l.travel = fyne.Size{}
		return
	}
	width := min(bounds.Width, bounds.Height*l.aspect)
	height := width / l.aspect
	margin := min(width, height) * 0.06
	usableWidth, usableHeight := width-2*margin, height-2*margin
	var textWidth float32
	for _, label := range []*widget.Label{l.caption, l.next} {
		if !label.Visible() {
			continue
		}
		textSize := l.theme.Size(label.SizeName)
		if label.SizeName == "" {
			textSize = l.theme.Size(theme.SizeNameText)
		}
		for _, line := range strings.Split(label.Text, "\n") {
			textWidth = max(textWidth, fyne.MeasureText(line, textSize, label.TextStyle).Width)
		}
	}
	panelWidth := min(usableWidth*.88, textWidth+2*l.theme.Size(theme.SizeNameInnerPadding)+18)
	var textHeight float32
	for _, label := range []*widget.Label{l.caption, l.next} {
		if label.Visible() {
			if textHeight > 0 {
				textHeight += theme.Padding()
			}
			label.Resize(fyne.NewSize(panelWidth, label.Size().Height))
			textHeight += label.MinSize().Height
		}
	}
	panelHeight := min(textHeight, usableHeight)
	panel := objects[0]
	panel.Resize(fyne.NewSize(panelWidth, panelHeight))
	l.travel = fyne.NewSize(usableWidth-panelWidth, usableHeight-panelHeight)
	l.origin = fyne.NewPos((bounds.Width-width)/2+margin, (bounds.Height-height)/2+margin)
	l.place(panel)
}

func (l *lyricCaptionLayout) place(panel fyne.CanvasObject) {
	panel.Move(fyne.NewPos(l.origin.X+l.travel.Width*l.anchor.X, l.origin.Y+l.travel.Height*l.anchor.Y))
}
