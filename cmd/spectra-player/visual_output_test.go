package main

import (
	"image"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestVisualOutputSharesFramesAndReopensWithoutStaleImage(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	first := image.NewRGBA(image.Rect(0, 0, 20, 10))
	output.showFrame(first)
	output.openWindow()
	one := output.window
	if !output.extra.frame.Visible() || output.extra.frame.Image != first {
		t.Fatal("second view did not receive current image")
	}
	output.openWindow()
	if output.window != one {
		t.Fatal("opened duplicate window")
	}
	next := image.NewRGBA(image.Rect(0, 0, 20, 10))
	output.showFrame(next)
	if output.main.frame.Image != next || output.extra.frame.Image != next {
		t.Fatal("two views did not receive the same image")
	}
	output.showStatus("OpenGL unavailable")
	if output.main.frame.Visible() || output.extra.frame.Visible() || output.extra.info.Text != "OpenGL unavailable" {
		t.Fatal("status not mirrored")
	}
	one.Close()
	if output.window != nil || output.extra != nil {
		t.Fatal("closed output still retained")
	}
	output.openWindow()
	if output.window == one || output.extra.frame.Visible() || output.extra.info.Text != "OpenGL unavailable" {
		t.Fatal("reopened with stale frame")
	}
}

func TestVisualOutputKeys(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	output.openWindow()
	window := output.window
	keys := window.Canvas().OnTypedKey()
	if window.FullScreen() {
		t.Fatal("opens full screen")
	}
	keys(&fyne.KeyEvent{Name: fyne.KeyF11})
	if !window.FullScreen() {
		t.Fatal("F11 did not enter full screen")
	}
	keys(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if window.FullScreen() || output.window != window {
		t.Fatal("first Esc should return to windowed mode")
	}
	keys(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if output.window != nil {
		t.Fatal("second Esc should close visuals window")
	}
}

func TestVisualOutputCaptionsStayInsideThePicture(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	main := output.main
	const line = "A full line of lyrics can be comfortably read when the shader is in a tall window.\nThe next line stays here too."
	output.showLyrics(line, "")
	if main.caption.wrapper.Visible() {
		t.Fatal("caption visible before a frame")
	}
	next := image.NewRGBA(image.Rect(0, 0, 800, 450))
	output.showFrame(next)
	if !main.caption.wrapper.Visible() || main.caption.label.Text != line || main.frame.Image != next {
		t.Fatal("current lyric was not shown above first frame")
	}
	short := "Short phrase"
	output.showLyrics(short, "")
	main.content.Resize(fyne.NewSize(400, 720))
	panel := main.caption.wrapper.Objects[0]
	shortHeight := panel.Size().Height
	output.showLyrics(line, "")
	if panel.Size().Height <= shortHeight {
		t.Fatalf("subtitle did not wrap: long height %.1f, short height %.1f", panel.Size().Height, shortHeight)
	}
	for _, frame := range []struct {
		w, h float32
		x, y float32
	}{
		{400, 720, 0, (720 - 225) / 2},
		{800, 300, (800 - 300*16/9.0) / 2, 0},
	} {
		main.content.Resize(fyne.NewSize(frame.w, frame.h))
		pos, size := panel.Position(), panel.Size()
		if pos.X <= frame.x || pos.X+size.Width >= frame.w-frame.x || pos.Y <= frame.y || pos.Y+size.Height >= frame.h-frame.y {
			t.Fatalf("caption escaped the picture: canvas %v, panel %v %v", frame, pos, size)
		}
		if pos.Y+size.Height < frame.h-frame.y-36 {
			t.Fatal("subtitle too far from the bottom of the picture")
		}
	}

	output.openWindow()
	if !output.extra.caption.wrapper.Visible() || output.extra.caption.label.Text != line {
		t.Fatal("second view did not receive the current lyric")
	}
	output.showLyrics("   ", "")
	if main.caption.wrapper.Visible() || output.extra.caption.wrapper.Visible() {
		t.Fatal("blank lyric did not clear both views")
	}
	output.showLyrics(short, "")
	output.showStatus("OpenGL unavailable")
	if main.caption.wrapper.Visible() || output.extra.caption.wrapper.Visible() {
		t.Fatal("caption covers unavailable-shader status")
	}
	output.showFrame(next)
	if !main.caption.wrapper.Visible() || !output.extra.caption.wrapper.Visible() {
		t.Fatal("caption did not return after shader recovered")
	}
}

func TestVisualOutputPreviewAndMovableCaption(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	output.showFrame(image.NewRGBA(image.Rect(0, 0, 800, 450)))
	output.main.content.Resize(fyne.NewSize(400, 720))
	current, next := "Paper lanterns drift", "Keep every word visible."
	output.showLyrics(current, "")
	caption := output.main.caption
	panel := caption.movable
	single := panel.Size().Height
	output.showLyrics(current, next)
	if !caption.next.Visible() || caption.next.Text != next || panel.Size().Height <= single {
		t.Fatal("next line did not appear under the current line")
	}

	output.openWindow()
	if output.extra.caption.label.Text != current || output.extra.caption.next.Text != next {
		t.Fatal("preview was not passed to new detached window")
	}
	start := panel.Position()
	extraStart := output.extra.caption.movable.Position()
	panel.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-20, -40)})
	if point := panel.Position(); point.X >= start.X || point.Y >= start.Y {
		t.Fatalf("caption did not move up-left: %v → %v", start, point)
	}
	if point := output.extra.caption.movable.Position(); point.X >= extraStart.X || point.Y >= extraStart.Y || output.extra.caption.layout.anchor != caption.layout.anchor {
		t.Fatal("detached caption did not retain the same relative position")
	}
	panel.DragEnd()
	persisted := loadLyricAnchor(a.Preferences())
	if persisted != caption.layout.anchor || persisted == defaultLyricAnchor() {
		t.Fatal("drag position was not persisted")
	}
	reopened := newVisualOutput(a, func(s string) string { return s })
	if reopened.main.caption.layout.anchor != persisted {
		t.Fatal("new visual output did not restore persisted position")
	}
	panel.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(-10000, 10000)})
	if output.anchor != fyne.NewPos(0, 1) {
		t.Fatalf("caption escaped bounds: %v", output.anchor)
	}
	output.resetLyricPlacement()
	if output.anchor != defaultLyricAnchor() || loadLyricAnchor(a.Preferences()) != output.anchor {
		t.Fatal("reset did not restore default placement")
	}

	output.showLyrics("  ", next)
	for _, view := range []*visualView{output.main, output.extra} {
		gap := view.caption
		if !gap.wrapper.Visible() || gap.label.Visible() || !gap.next.Visible() || gap.next.Text != next {
			t.Fatal("timed blank line did not show the preview on its own")
		}
	}
	output.showLyrics("", "")
	if caption.wrapper.Visible() || output.extra.caption.wrapper.Visible() {
		t.Fatal("caption stayed visible without either line")
	}
}

func TestDetachedVisualsMenuCanToggleFullscreenWithoutKeyboard(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	var shownTo fyne.Window
	var label string
	var sharedSetting bool
	output.contextMenu = func(window fyne.Window, fullscreen *fyne.MenuItem) *fyne.Menu {
		shownTo, label = window, fullscreen.Label
		return fyne.NewMenu("Visuals", fullscreen, fyne.NewMenuItem("Shared setting", func() {
			sharedSetting = true
		}))
	}
	output.openWindow()
	window := output.window
	c := window.Canvas()
	surface := c.Content().(*visualContext)

	openMenu := func() *widget.PopUpMenu {
		t.Helper()
		test.MoveMouse(c, fyne.NewPos(150, 100))
		test.TapCanvas(c, fyne.CurrentApp().Driver().AbsolutePositionForObject(surface.corner).Add(fyne.NewPos(5, 5)))
		popup, ok := c.Focused().(*widget.PopUpMenu)
		if !ok || shownTo != window {
			t.Fatal("corner button did not open settings on the detached canvas")
		}
		return popup
	}
	tapItem := func(item fyne.CanvasObject) {
		t.Helper()
		tap := fyne.CurrentApp().Driver().AbsolutePositionForObject(item).Add(fyne.NewPos(8, 8))
		test.TapCanvas(c, tap)
	}
	popup := openMenu()
	if label != "Vollbild" {
		t.Fatalf("fullscreen command should be discoverable before entering, got %q", label)
	}
	tapItem(popup.Items[0])
	if !window.FullScreen() || c.Overlays().Top() != nil {
		t.Fatal("clicking the fullscreen menu item did not enter fullscreen and dismiss the menu")
	}
	popup = openMenu()
	if label != "Vollbild verlassen" {
		t.Fatalf("the click to leave fullscreen should also be visible, got %q", label)
	}
	tapItem(popup.Items[0])
	if window.FullScreen() || output.window != window {
		t.Fatal("leaving fullscreen must preserve the window")
	}
	tapItem(openMenu().Items[1])
	if !sharedSetting {
		t.Fatal("shared visual settings are not usable in the detached menu")
	}
	test.MoveMouse(c, fyne.NewPos(-1, -1))
	if surface.corner.face.Visible() {
		t.Fatal("the detached menu button should hide outside the visuals")
	}
}

func TestOpeningFullscreenReusesDetachedWindowAndDoubleClickCanExit(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	output.openFullscreen()
	window := output.window
	if window == nil || !window.FullScreen() {
		t.Fatal("the main Visuals menu command should open the detached window in fullscreen")
	}
	output.openFullscreen()
	if output.window != window || !window.FullScreen() {
		t.Fatal("opening fullscreen again must not create another window or leave fullscreen")
	}
	surface := window.Canvas().Content().(*visualContext)
	test.DoubleTap(surface)
	if window.FullScreen() || output.window != window {
		t.Fatal("double click while already fullscreen should return to windowed mode")
	}
	// The Fyne headless driver cannot determine a native monitor. Do not
	// request a move to an arbitrary monitor through a double click.
	test.DoubleTap(surface)
	if window.FullScreen() {
		t.Fatal("double click should not enter when the monitor cannot be determined")
	}
}

func TestNativeMaximizeUsesSameControlsAndVideoDestination(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	output.openWindow()
	t.Cleanup(output.closeWindow)
	output.resetVideoModes(true)
	f := output.fullscreen
	entered, restored := 0, 0
	maximized := false
	f.nativeActive = func(fyne.Window) (bool, bool) { return maximized, true }
	f.nativeSet = func(_ fyne.Window, on bool) (bool, error) {
		maximized = on
		if on {
			entered++
		} else {
			restored++
		}
		return true, nil
	}
	f.menuItem().Action()
	if entered != 1 || !f.active() || f.window.FullScreen() || !output.detachedOnly {
		t.Fatal("borderless video did not enter without exclusive Fyne fullscreen")
	}
	if item := f.menuItem(); item.Label != "Fenster wiederherstellen" {
		t.Fatalf("unexpected active fullscreen command: %s", item.Label)
	}
	f.key(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if restored != 1 || f.active() || output.detachedOnly || output.window != f.window {
		t.Fatal("Escape should restore the window, not close it")
	}
}
