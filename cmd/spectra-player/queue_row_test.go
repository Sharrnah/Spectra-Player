package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"
)

func TestQueueRowSingleAndDoubleTap(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.Localizer{})
	q.data.Append([]string{"alpha.mp3", "beta.mp3"})
	var loaded []string
	q.load = func(path string) error { loaded = append(loaded, path); return nil }
	w.SetContent(q.panel())
	w.Resize(fyne.NewSize(600, 600))

	// Simulate the same widget binding to a new item after virtualization.
	row := newQueueRow(q)
	w.SetContent(row)
	row.bind(0)
	test.Tap(row)
	if q.selected != 0 || len(loaded) != 0 {
		t.Fatalf("single tap selected=%d, loaded=%v", q.selected, loaded)
	}
	row.bind(1)
	test.DoubleTap(row)
	if q.selected != 1 || q.data.Current != 1 || !slices.Equal(loaded, []string{"beta.mp3"}) {
		t.Fatalf("double tap selected=%d, current=%d, loaded=%v", q.selected, q.data.Current, loaded)
	}
}

func TestQueueDropIndex(t *testing.T) {
	for _, c := range []struct {
		name         string
		x, y, offset float32
		want         int
	}{
		{"first row", 20, 2, 0, 0},
		{"scrolled down two rows", 20, 6, 60, 2},
		{"past last row in viewport", 20, 95, 60, 3},
		{"outside left", -3, 5, 0, -1},
		{"outside bottom", 2, 100, 0, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := queueDropIndex(fyne.NewPos(c.x, c.y), fyne.NewSize(50, 100), c.offset, 30, 4)
			if got != c.want {
				t.Fatalf("drop index = %d, want %d", got, c.want)
			}
		})
	}
}

func TestQueueMoveTracksRemapsSelectionAndPlayingItem(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.Localizer{})
	q.data.Append([]string{"alpha.mp3", "beta.mp3", "gamma.mp3"})
	q.data.Current = 1
	w.SetContent(q.panel())
	w.Resize(fyne.NewSize(600, 600))

	q.move(0, 2)
	if q.selected != 2 || q.data.Current != 0 || !slices.Equal(q.data.Tracks, []string{"beta.mp3", "gamma.mp3", "alpha.mp3"}) {
		t.Fatalf("move selected=%d, current=%d, tracks=%v", q.selected, q.data.Current, q.data.Tracks)
	}
	q.move(0, 1)
	if q.selected != 1 || q.data.Current != 1 || !slices.Equal(q.data.Tracks, []string{"gamma.mp3", "beta.mp3", "alpha.mp3"}) {
		t.Fatalf("move playing item selected=%d, current=%d, tracks=%v", q.selected, q.data.Current, q.data.Tracks)
	}
}

func newTestQueue(win fyne.Window, prefs fyne.Preferences, engine *player.Engine, load func(string) error, closed <-chan struct{}, locale i18n.Localizer) *queueUI {
	return newQueue(win, prefs, engine, load, closed, locale, &errorDialogs{window: win, tr: locale.T})
}

func newTestEffects(win fyne.Window, prefs fyne.Preferences, tr func(string) string, closed <-chan struct{}) *effectsUI {
	return newEffects(win, prefs, tr, closed, &errorDialogs{window: win, tr: tr})
}

func TestQueueDeleteOnlyWhileListFocusedAndVisible(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.Localizer{})
	path := filepath.Join(t.TempDir(), "keep.mp3")
	if err := os.WriteFile(path, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	q.data.Tracks = []string{path, "other.mp3", path}
	q.data.Current = 2
	entry := widget.NewEntry()
	tabs := container.NewAppTabs(container.NewTabItem("Queue", q.panel()), container.NewTabItem("Other", entry))
	w.SetContent(tabs)
	w.Resize(fyne.NewSize(600, 600))
	del := &fyne.KeyEvent{Name: fyne.KeyDelete}
	w.Canvas().Focus(q.list)
	q.list.TypedKey(del)
	if len(q.data.Tracks) != 3 {
		t.Fatal("Delete without a selection changed the queue")
	}
	q.list.Select(0)
	tabs.SelectIndex(1)
	w.Canvas().Focus(entry)
	q.list.TypedKey(del)
	if len(q.data.Tracks) != 3 {
		t.Fatal("Delete with another tab and text input focused changed the queue")
	}
	tabs.SelectIndex(0)
	w.Canvas().Focus(q.list)
	modal := widget.NewModalPopUp(widget.NewLabel("test"), w.Canvas())
	modal.Show()
	q.list.TypedKey(del)
	if len(q.data.Tracks) != 3 {
		t.Fatal("Delete while a modal is shown changed the queue")
	}
	modal.Hide()
	w.Canvas().Focus(q.list)
	q.list.TypedKey(del)
	if !slices.Equal(q.data.Tracks, []string{"other.mp3", path}) || q.data.Current != 1 || q.selected != -1 {
		t.Fatalf("wrong duplicate removed: tracks=%v, current=%d, selected=%d", q.data.Tracks, q.data.Current, q.selected)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep me" {
		t.Fatalf("Delete altered the file: %q, %v", data, err)
	}
	q.list.TypedKey(del)
	if len(q.data.Tracks) != 2 {
		t.Fatal("second Delete without a selection changed the queue")
	}
}

func TestQueueSecondaryTapSelectsRowAndRejectsRecycledPress(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.New(i18n.German))
	q.data.Tracks = []string{"same.mp3", "same.mp3", "other.mp3"}
	q.data.Current = 0
	panel := q.panel()
	row := newQueueRow(q)
	w.SetContent(container.NewBorder(row, nil, nil, nil, panel))
	w.Resize(fyne.NewSize(600, 600))
	q.list.Select(2)

	row.bind(0)
	row.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	row.bind(1)
	test.TapSecondary(row)
	if q.selected != 2 || w.Canvas().Overlays().Top() != nil {
		t.Fatal("recycled row showed a popup for a different duplicate")
	}
	row.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	test.TapSecondary(row)
	menu, ok := w.Canvas().Focused().(*widget.PopUpMenu)
	if q.selected != 1 || !ok || w.Canvas().Overlays().Top() == nil {
		t.Fatalf("right click did not focus the row menu: selected=%d, focus=%T", q.selected, w.Canvas().Focused())
	}
	for range 4 {
		menu.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	}
	menu.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEnter})
	if !slices.Equal(q.data.Tracks, []string{"same.mp3", "other.mp3"}) || q.selected != -1 || q.data.Current != 0 {
		t.Fatalf("popup Remove did not remove the targeted occurrence: tracks=%v, selected=%d", q.data.Tracks, q.selected)
	}
}

func TestQueueMenusCannotRemoveAfterReorder(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.New(i18n.German))
	q.data.Tracks = []string{"same.mp3", "other.mp3", "same.mp3"}
	w.SetContent(q.panel())
	q.list.Select(0)
	removeFromMore := findMenuEntry(t, q.queueMenuItems(), "Entfernen")
	removeFromRow := findMenuEntry(t, q.rowMenuItems(2, true), "Entfernen")
	q.move(0, 1)
	removeFromMore.Action()
	removeFromRow.Action()
	if !slices.Equal(q.data.Tracks, []string{"other.mp3", "same.mp3", "same.mp3"}) {
		t.Fatalf("stale action changed the queue after revision changed: %v", q.data.Tracks)
	}
}

func TestQueueMarkerTracksPlaybackAndRecycledRows(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.Localizer{})
	q.data.Tracks = []string{"same.mp3", "same.mp3"}
	q.data.Current = 1
	q.ended = true // no autoplay during the end-state assertion
	panel := q.panel()
	row := newQueueRow(q)
	w.SetContent(container.NewBorder(row, nil, nil, nil, panel))
	w.Resize(fyne.NewSize(600, 600))
	row.bind(1)
	if !row.number.Visible() || row.icon.Visible() {
		t.Fatal("remembered but unloaded track should show its number")
	}
	lead := row.name.Position()
	q.tick(player.Snapshot{Path: "same.mp3", Playing: true})
	row.bind(1)
	if row.number.Visible() || !row.icon.Visible() || row.icon.Resource.Name() != theme.MediaPlayIcon().Name() || row.name.Position() != lead {
		t.Fatalf("playing marker missing or title moved: icon=%s position=%v", row.icon.Resource.Name(), row.name.Position())
	}
	q.tick(player.Snapshot{Path: "same.mp3"})
	row.bind(1)
	if row.number.Visible() || !row.icon.Visible() || row.icon.Resource.Name() != theme.MediaPauseIcon().Name() {
		t.Fatal("paused track has not switched to pause icon")
	}
	row.bind(0)
	if !row.number.Visible() || row.number.Text != "01" || row.icon.Visible() {
		t.Fatal("duplicate path leaked a playback indicator onto its other occurrence")
	}
	q.ended = true
	q.tick(player.Snapshot{Path: "same.mp3", Finished: true})
	row.bind(1)
	if !row.number.Visible() || row.icon.Visible() {
		t.Fatal("finished track still displays an active marker")
	}
}
