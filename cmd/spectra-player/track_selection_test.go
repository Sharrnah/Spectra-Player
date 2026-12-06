package main

import (
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestQueueExtendedSelectionAndDelete(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("Queue")
	q := newTestQueue(win, a.Preferences(), player.New(), func(string) error {
		t.Fatal("selecting a range started playback")
		return nil
	}, nil, i18n.New(i18n.German))
	q.data.Tracks = []string{"same.mp3", "b.mp3", "same.mp3", "d.mp3", "e.mp3"}
	q.data.Current = 2
	panel := q.panel()
	row := newQueueRow(q)
	win.SetContent(container.NewBorder(row, nil, nil, nil, panel))
	win.Resize(fyne.NewSize(800, 600))

	click := func(i int, mod fyne.KeyModifier) {
		row.bind(i)
		pos := fyne.NewPos(1, 1)
		event := &desktop.MouseEvent{
			PointEvent: fyne.PointEvent{
				Position:         pos,
				AbsolutePosition: fyne.CurrentApp().Driver().AbsolutePositionForObject(row).Add(pos),
			},
			Button: desktop.MouseButtonPrimary, Modifier: mod,
		}
		row.MouseDown(event)
		row.MouseUp(event)
		if q.list.cursor != i {
			t.Fatalf("selection was not applied on release for row %d", i)
		}
		before := q.list.indices()
		// The Fyne click callback may arrive after the system double-click timeout.
		row.Tapped(&event.PointEvent)
		if !slices.Equal(q.list.indices(), before) {
			t.Fatal("deferred click reapplied the selection")
		}
	}
	click(0, 0)
	click(1, fyne.KeyModifierShift)
	click(4, fyne.KeyModifierControl)
	if got := q.list.indices(); !slices.Equal(got, []int{0, 1, 4}) {
		t.Fatalf("mixed selection %v", got)
	}
	click(1, fyne.KeyModifierControl)
	if got := q.list.indices(); !slices.Equal(got, []int{0, 4}) {
		t.Fatalf("Ctrl-click must deselect one occurrence, got %v", got)
	}
	row.bind(0)
	if !row.selection.Visible() {
		t.Fatal("selected occurrence has no highlight")
	}
	row.bind(2)
	if row.selection.Visible() {
		t.Fatal("unselected duplicate reused a highlight")
	}

	row.bind(4)
	test.TapSecondary(row)
	menu, ok := win.Canvas().Focused().(*widget.PopUpMenu)
	if !ok || !slices.Equal(q.list.indices(), []int{0, 4}) {
		t.Fatalf("right click should preserve the selected rows, got %v", q.list.indices())
	}
	menu.Hide()
	win.Canvas().Focus(q.list)
	q.list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if !slices.Equal(q.data.Tracks, []string{"b.mp3", "same.mp3", "d.mp3"}) || q.data.Current != 1 {
		t.Fatalf("bulk removal changed the wrong occurrences: %+v", q.data)
	}

	q.list.TypedShortcut(&fyne.ShortcutSelectAll{})
	findMenuEntry(t, q.queueMenuItems(), "Entfernen").Action()
	if len(q.data.Tracks) != 0 || q.data.Current != -1 {
		t.Fatalf("Ctrl+A then menu remove left tracks: %+v", q.data)
	}
}

func TestPlaylistEditorBulkDeleteIsDraftOnlyUntilSave(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("Playlists")
	locale := i18n.New(i18n.German)
	q := newTestQueue(win, a.Preferences(), player.New(), nil, nil, locale)
	q.panel()
	original := []string{"same.mp3", "b.mp3", "same.mp3", "d.mp3"}
	q.data.Tracks = slices.Clone(original)
	q.data.Current = 2
	p := newSavedLists(win, q, locale.T)
	if err := p.data.Save("Test", original); err != nil {
		t.Fatal(err)
	}
	win.SetContent(p.panel())
	win.Resize(fyne.NewSize(800, 600))
	p.list.Select(0)
	p.editSelectedTracks()
	e := p.editor
	e.list.click(0, 0)
	e.list.click(3, fyne.KeyModifierControl)
	if !e.up.Disabled() || !e.down.Disabled() || e.remove.Disabled() {
		t.Fatal("multi-select should enable removal but not single-row moves")
	}
	e.list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDelete})
	if !slices.Equal(e.draft.tracks, []string{"b.mp3", "same.mp3"}) {
		t.Fatalf("unexpected draft contents %v", e.draft.tracks)
	}
	if tracks, _ := p.data.Tracks("Test"); !slices.Equal(tracks, original) {
		t.Fatalf("uncommitted draft changed persisted tracks: %v", tracks)
	}
	test.Tap(e.save)
	if tracks, _ := p.data.Tracks("Test"); !slices.Equal(tracks, []string{"b.mp3", "same.mp3"}) {
		t.Fatalf("Save did not persist the bulk edit: %v", tracks)
	}
	if !slices.Equal(q.data.Tracks, original) || q.data.Current != 2 {
		t.Fatalf("playlist edit touched the live queue: %+v", q.data)
	}
}
