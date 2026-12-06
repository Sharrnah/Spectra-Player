package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestVisualCornerMenuAndKeyboard(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("Visuals")
	var opens int
	content := newVisualControls(win, widget.NewLabel("Visual surface"), func() *fyne.Menu {
		opens++
		return fyne.NewMenu("Visuals", fyne.NewMenuItem("Options", func() {}))
	})
	win.SetContent(content)
	win.Resize(fyne.NewSize(800, 600))

	c := win.Canvas()
	surface := content.(*visualContext)
	if surface.corner.face.Visible() {
		t.Fatal("corner button should start hidden")
	}
	test.TapCanvas(c, fyne.NewPos(c.Size().Width-20, 20))
	if opens != 0 {
		t.Fatal("the hidden corner must not open the menu")
	}

	// Move and click through the canvas, testing actual overlay hit-testing.
	test.MoveMouse(c, fyne.NewPos(150, 100))
	if !surface.corner.face.Visible() {
		t.Fatal("entering the visual did not reveal the corner")
	}
	point := fyne.CurrentApp().Driver().AbsolutePositionForObject(surface.corner).Add(fyne.NewPos(5, 5))
	test.MoveMouse(c, point)
	test.TapCanvas(c, point)
	if opens != 1 || c.Overlays().Top() == nil {
		t.Fatal("corner button did not open the visual menu")
	}
	c.Focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if c.Overlays().Top() != nil {
		t.Fatal("Escape did not dismiss the visual menu")
	}
	test.MoveMouse(c, fyne.NewPos(-1, -1))
	if surface.corner.face.Visible() {
		t.Fatal("leaving the visual did not hide the corner")
	}

	c.FocusNext()
	if c.Focused() != surface || !surface.corner.face.Visible() {
		t.Fatalf("visual options did not appear on keyboard focus, got %T", c.Focused())
	}
	c.Focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if opens != 2 || c.Overlays().Top() == nil {
		t.Fatal("keyboard did not open the visual menu")
	}
	c.Focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	c.Unfocus()
	if surface.corner.face.Visible() {
		t.Fatal("corner remained visible after keyboard focus was removed")
	}

	surface.TappedSecondary(&fyne.PointEvent{AbsolutePosition: fyne.NewPos(200, 200)})
	if opens != 3 || c.Overlays().Top() == nil {
		t.Fatal("secondary tap no longer opens the same menu")
	}
}

func TestVisualMenuHeadingFitsCanvas(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	label := "冬の音楽 " + strings.Repeat("Long name ", 30)
	got := visualMenuHeading(label, 375)
	if !strings.HasPrefix(got, "冬の音楽") || !strings.HasSuffix(got, "…") ||
		fyne.MeasureText(got, theme.TextSize(), fyne.TextStyle{}).Width > 295 {
		t.Fatalf("menu heading did not preserve the useful prefix and fit: %q", got)
	}
}
