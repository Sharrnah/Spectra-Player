package main

import (
	"testing"

	"example.local/spectra-player/internal/spectrapack"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestUtilityPopupDismissesOnBackdropWithoutClickThrough(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("test")
	hit := 0
	win.SetContent(widget.NewButton("behind", func() { hit++ }))
	win.Resize(fyne.NewSize(800, 600))
	popup := newUtilityPopup(win, "Utility", "Close", widget.NewLabel("Content"))
	popup.Show()
	if win.Canvas().Overlays().Top() == nil {
		t.Fatal("dialog was not shown")
	}
	test.TapCanvas(win.Canvas(), fyne.NewPos(20, 20))
	if win.Canvas().Overlays().Top() != nil || hit != 0 {
		t.Fatal("backdrop did not consume the click and close the popup")
	}
}

func TestEffectPickerKeyboardSearchAndEscape(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("test")
	win.Resize(fyne.NewSize(840, 620))
	e := newTestEffects(win, a.Preferences(), func(s string) string { return s }, nil)
	win.SetContent(widget.NewLabel("Visuals"))
	e.finishPack(spectrapack.Pack{Name: "Night", Effects: []spectrapack.Effect{
		{Name: "Stars", Source: "red"}, {Name: "Moon", Source: "blue"},
	}}, "night.zip", false)
	if e.selectionLabel() != "Night · Stars" {
		t.Fatalf("effect header = %q", e.selectionLabel())
	}
	e.chooseEffect()
	field, ok := win.Canvas().Focused().(*dismissibleEntry)
	if !ok {
		t.Fatal("search not focused")
	}
	field.SetText("nothing")
	field.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if e.selected != "Stars" || win.Canvas().Overlays().Top() == nil {
		t.Fatal("empty results changed the effect or closed search")
	}
	field.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if e.selected != "Stars" || win.Canvas().Overlays().Top() != nil {
		t.Fatal("escape did not cancel selection")
	}
	e.chooseEffect()
	field, ok = win.Canvas().Focused().(*dismissibleEntry)
	if !ok {
		t.Fatal("search not refocused")
	}
	field.SetText("moon")
	field.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if e.selected != "Moon" || e.selectionLabel() != "Night · Moon" || win.Canvas().Overlays().Top() != nil {
		t.Fatal("enter did not choose the first matching effect")
	}
	e.unloadPack()
	if e.selectionLabel() != "Audiopegel" {
		t.Fatal("stale pack name after close")
	}
}

func TestVisualContextUsesCanvasCoordinates(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	var got fyne.Position
	v := newVisualContext(widget.NewLabel("visuals"), func(pos fyne.Position) { got = pos })
	v.TappedSecondary(&fyne.PointEvent{Position: fyne.NewPos(2, 3), AbsolutePosition: fyne.NewPos(50, 80)})
	if got != fyne.NewPos(50, 80) {
		t.Fatalf("context menu origin = %v", got)
	}
}

func TestDetachedEffectPickerTargetsItsOwnCanvas(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	main := a.NewWindow("Player")
	extra := a.NewWindow("Visuals")
	main.SetContent(widget.NewLabel("Player"))
	extra.SetContent(widget.NewLabel("Visuals"))
	e := newTestEffects(main, a.Preferences(), func(s string) string { return s }, nil)
	detached := fyne.Window(extra)
	e.extraWindow = func() fyne.Window { return detached }
	e.finishPack(spectrapack.Pack{Name: "Night", Effects: []spectrapack.Effect{
		{Name: "Stars", Source: "red"}, {Name: "Moon", Source: "blue"},
	}}, "night.zip", false)
	e.chooseEffectIn(extra)
	field, ok := extra.Canvas().Focused().(*dismissibleEntry)
	if !ok || main.Canvas().Overlays().Top() != nil {
		t.Fatal("effect search must open in the active visuals window, not the main player")
	}
	field.SetText("Moon")
	field.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if e.selected != "Moon" || extra.Canvas().Overlays().Top() != nil {
		t.Fatal("shared effect selection did not update from the detached visual settings")
	}
	if e.packNoticeWindow(extra) != extra {
		t.Fatal("pack notices should use the originating window")
	}
	extra.Close()
	detached = nil
	if e.packNoticeWindow(extra) != main {
		t.Fatal("pack notices must fall back to the main window after the detached one closes")
	}
}
