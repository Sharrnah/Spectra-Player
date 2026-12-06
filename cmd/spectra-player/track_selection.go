package main

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Track lists share the same selection behavior, separate from playback and
// from Fyne's single-selection List. Indices distinguish duplicate tracks.
type trackList struct {
	widget.List
	rows          map[int]bool
	anchor        int
	lead          int
	cursor        int
	onChanged     func(int)
	canHandleKeys func() bool
	remove        func()
}

func newTrackList(length func() int, create func() fyne.CanvasObject, update func(int, fyne.CanvasObject), onChanged func(int), canHandleKeys func() bool, remove func()) *trackList {
	l := &trackList{anchor: -1, lead: -1, cursor: -1, onChanged: onChanged, canHandleKeys: canHandleKeys, remove: remove}
	l.ExtendBaseWidget(l)
	l.Length, l.CreateItem, l.UpdateItem = length, create, update
	l.OnSelected = func(i int) {
		// A click on a row's outer padding can reach Fyne's own list item.
		l.List.UnselectAll()
		l.change(i, 0)
	}
	l.OnHighlighted = func(i int) { l.cursor = i }
	return l
}

func (l *trackList) Select(i widget.ListItemID) {
	if l.change(i, 0) {
		l.ScrollTo(i)
	}
}

func (l *trackList) UnselectAll() {
	l.rows, l.anchor, l.lead = nil, -1, -1
	l.changed()
}

func (l *trackList) change(i int, mod fyne.KeyModifier) bool {
	if i < 0 || i >= l.Length() {
		return false
	}
	toggle := mod&(fyne.KeyModifierControl|fyne.KeyModifierSuper) != 0
	extend := mod&fyne.KeyModifierShift != 0
	if extend && l.anchor >= 0 && l.anchor < l.Length() {
		if !toggle {
			l.rows = make(map[int]bool)
		}
		if l.rows == nil {
			l.rows = make(map[int]bool)
		}
		for j := min(l.anchor, i); j <= max(l.anchor, i); j++ {
			l.rows[j] = true
		}
		l.lead = i
	} else if toggle && !extend {
		if l.rows == nil {
			l.rows = make(map[int]bool)
		}
		if l.rows[i] {
			delete(l.rows, i)
			if l.lead == i {
				l.lead = -1
				for j := range l.rows {
					if l.lead < 0 || j < l.lead {
						l.lead = j
					}
				}
			}
		} else {
			l.rows[i] = true
			l.lead = i
		}
		l.anchor = i
	} else {
		l.rows = map[int]bool{i: true}
		l.anchor, l.lead = i, i
	}
	l.cursor = i
	l.changed()
	return true
}

func (l *trackList) changed() {
	l.onChanged(l.lead)
	l.Refresh()
}

func (l *trackList) isSelected(index int) bool {
	return l != nil && l.rows[index]
}

func (l *trackList) indices() []int {
	indices := make([]int, 0, len(l.rows))
	for i := range l.rows {
		indices = append(indices, i)
	}
	slices.Sort(indices)
	return indices
}

func (l *trackList) focusRow(index int) {
	if c := fyne.CurrentApp().Driver().CanvasForObject(l); c != nil {
		c.Focus(l)
	}
	l.Highlight(index)
}

func (l *trackList) click(index int, mod fyne.KeyModifier) {
	l.change(index, mod)
	l.focusRow(index)
}

func (l *trackList) context(index int) {
	if !l.isSelected(index) {
		l.change(index, 0)
	}
	l.focusRow(index)
}

func (l *trackList) TypedKey(event *fyne.KeyEvent) {
	switch event.Name {
	case fyne.KeyDelete:
		if l.remove != nil && l.canHandleKeys() {
			l.remove()
		}
	case fyne.KeySpace:
		l.Select(max(l.cursor, 0))
	default:
		l.List.TypedKey(event)
	}
}

func (l *trackList) TypedShortcut(shortcut fyne.Shortcut) {
	if _, ok := shortcut.(*fyne.ShortcutSelectAll); !ok || !l.canHandleKeys() || l.Length() == 0 {
		return
	}
	l.rows = make(map[int]bool, l.Length())
	for i := range l.Length() {
		l.rows[i] = true
	}
	l.anchor, l.lead = 0, max(0, min(l.cursor, l.Length()-1))
	l.changed()
}

func paintTrackSelection(background *canvas.Rectangle, selected bool) {
	if selected {
		background.FillColor = theme.SelectionColor()
		background.CornerRadius = theme.Size(theme.SizeNameSelectionRadius)
		background.Show()
		background.Refresh()
	} else {
		background.Hide()
	}
}
