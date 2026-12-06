package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// lyricScroller lets Fyne wrap at the actual viewport width before asking its
// vertical scroll container to measure the document height.
type lyricScroller struct {
	view          *fyne.Container
	body          *fyne.Container
	scroll        *container.Scroll
	layoutContent func(float32)
}

func newLyricScroller(layoutContent func(float32)) *lyricScroller {
	s := &lyricScroller{body: container.NewVBox(), layoutContent: layoutContent}
	s.scroll = container.NewVScroll(s.body)
	s.scroll.SetMinSize(fyne.NewSize(32, 32))
	s.view = container.New(s, s.scroll)
	return s
}

func (s *lyricScroller) MinSize([]fyne.CanvasObject) fyne.Size { return s.scroll.MinSize() }

func (s *lyricScroller) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	if s.layoutContent != nil {
		room := fyne.CurrentApp().Settings().Theme().Size(theme.SizeNameScrollBar)
		s.layoutContent(max(1, size.Width-room))
	}
	s.scroll.Resize(size)
}

type lyricList struct {
	*lyricScroller
	rows   []*lyricRow
	width  float32
	active int
}

func newLyricList() *lyricList {
	l := &lyricList{active: -1, width: 320}
	l.lyricScroller = newLyricScroller(func(width float32) {
		if l.width == width {
			return
		}
		l.width = width
		l.measureRows()
	})
	return l
}

func (l *lyricList) setLines(rows []*lyricRow) {
	l.rows, l.active = rows, -1
	objects := make([]fyne.CanvasObject, len(rows))
	for i, row := range rows {
		objects[i] = row
	}
	l.body.Objects = objects
	l.measureRows()
	l.body.Refresh()
	l.scroll.ScrollToTop()
	l.scroll.Refresh()
}

func (l *lyricList) measureRows() {
	for _, row := range l.rows {
		row.measure(l.width)
	}
}

func (l *lyricList) mark(index int) {
	if l.active >= 0 {
		l.rows[l.active].setActive(false)
	}
	l.active = index
	if l.active >= 0 {
		l.rows[index].setActive(true)
	}
}

func (l *lyricList) follow() {
	if l.active < 0 {
		return
	}
	row := l.rows[l.active]
	height := l.scroll.Size().Height
	// Keep the next lines in sight, but show the start of exceptionally long lines.
	lead := max(0, min(height*.33, height-row.Size().Height))
	l.scroll.ScrollToOffset(fyne.NewPos(0, max(0, row.Position().Y-lead)))
}

type lyricRow struct {
	widget.BaseWidget
	time, words *widget.Label
	background  *canvas.Rectangle
	click       func()
	height      float32
	timeWidth   float32
}

func newLyricRow(timestamp, words string, click func()) *lyricRow {
	r := &lyricRow{
		time:       widget.NewLabelWithStyle(timestamp, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true}),
		words:      widget.NewLabel(words),
		background: canvas.NewRectangle(theme.SelectionColor()),
		click:      click,
	}
	r.words.Wrapping = fyne.TextWrapWord
	r.time.SizeName = theme.SizeNameCaptionText
	r.ExtendBaseWidget(r)
	r.timeWidth = r.time.MinSize().Width
	r.background.CornerRadius = r.Theme().Size(theme.SizeNameInputRadius)
	r.background.Hide()
	return r
}

func (r *lyricRow) Tapped(*fyne.PointEvent) { r.click() }

func (r *lyricRow) measure(width float32) {
	r.words.Resize(fyne.NewSize(max(1, width-r.timeWidth), r.words.Size().Height))
	r.height = max(r.time.MinSize().Height, r.words.MinSize().Height)
}

func (r *lyricRow) setActive(active bool) {
	if active {
		r.background.Show()
	} else {
		r.background.Hide()
	}
}

func (r *lyricRow) CreateRenderer() fyne.WidgetRenderer {
	return &lyricRowRenderer{row: r, objects: []fyne.CanvasObject{r.background, r.time, r.words}}
}

type lyricRowRenderer struct {
	row     *lyricRow
	objects []fyne.CanvasObject
}

func (r *lyricRowRenderer) Layout(size fyne.Size) {
	row := r.row
	row.background.Resize(size)
	row.time.Resize(fyne.NewSize(row.timeWidth, row.time.MinSize().Height))
	row.words.Move(fyne.NewPos(row.timeWidth, 0))
	row.words.Resize(fyne.NewSize(max(1, row.words.Size().Width), size.Height))
}

func (r *lyricRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(1, max(r.row.time.MinSize().Height, r.row.height))
}
func (r *lyricRowRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *lyricRowRenderer) Refresh() {
	r.row.background.FillColor = r.row.Theme().Color(theme.ColorNameSelection, fyne.CurrentApp().Settings().ThemeVariant())
	r.row.background.Refresh()
}
func (r *lyricRowRenderer) Destroy() {}
