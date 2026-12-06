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

	// Click the corner via the canvas, not the widget, to test overlay hit-testing.
	c := win.Canvas()
	point := fyne.NewPos(c.Size().Width-20, 20)
	test.TapCanvas(c, point)
	if opens != 1 || c.Overlays().Top() == nil {
		t.Fatal("corner button did not open the visual menu")
	}
	c.Focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if c.Overlays().Top() != nil {
		t.Fatal("Escape did not dismiss the visual menu")
	}

	c.FocusNext()
	button, ok := c.Focused().(*widget.Button)
	if !ok || button.Icon != theme.MoreHorizontalIcon() {
		t.Fatalf("visual options button not keyboard focusable, got %T", c.Focused())
	}
	button.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	if opens != 2 || c.Overlays().Top() == nil {
		t.Fatal("keyboard did not open the visual menu")
	}
	c.Focused().TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})

	surface := content.(*fyne.Container).Objects[0].(*visualContext)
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
