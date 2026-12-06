package main

import (
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestPackPopupFitsThreeDuplicatePacksWithoutScroll(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("Effects")
	win.Resize(fyne.NewSize(630, 432))
	e := newTestEffects(win, a.Preferences(), func(in string) string { return in }, nil)
	win.SetContent(widget.NewLabel("Visuals"))
	e.finishPack(demoPack("Air"), "Air/Air.zip", false)
	e.finishPack(demoPack("Air"), "Packs/Air", false)
	e.finishPack(demoPack("Air"), "Other/Air.zip", false)
	e.setMix(true)
	e.showPacks()

	var scroll *container.Scroll
	var titles []string
	seen := map[fyne.CanvasObject]bool{}
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if seen[o] {
			return
		}
		seen[o] = true
		switch v := o.(type) {
		case *container.Scroll:
			scroll = v
			walk(v.Content)
		case *fyne.Container:
			for _, child := range v.Objects {
				walk(child)
			}
		case *widget.Button:
			if strings.HasPrefix(v.Text, "Air · ") {
				titles = append(titles, strings.ReplaceAll(v.Text, "\\", "/"))
			}
		case fyne.Widget:
			for _, child := range test.WidgetRenderer(v).Objects() {
				walk(child)
			}
		}
	}
	walk(win.Canvas().Overlays().Top())
	if scroll == nil || scroll.MinSize().Height < scroll.Content.MinSize().Height {
		t.Fatalf("three single-line entries must fit the viewport, scroll=%v", scroll != nil)
	}
	if want := []string{"Air · Air/Air.zip", "Air · Packs/Air", "Air · Other/Air.zip"}; !reflect.DeepEqual(titles, want) {
		t.Fatalf("pack captions: got %q; want %q", titles, want)
	}
}

func TestPackListUsesAvailableHeightAndKeepsZipSuffix(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	if got := packListHeight(125, 432, 210); got != 125 {
		t.Fatalf("clipped three rows: %v", got)
	}
	if got := packListHeight(725, 432, 210); got <= 0 || got >= 222 {
		t.Fatalf("large list should stay inside the window: %v", got)
	}
	const width = 206
	title := fitPackRow("Ein langer Pack-Name mit mehr als einer Zeile", "Lange Namensliste/extrem langes Spezialpaket 2026.zip", width)
	measure := fyne.MeasureText(title, theme.TextSize(), fyne.TextStyle{Bold: true})
	if measure.Width > width || !strings.Contains(title, " · ") || !strings.HasSuffix(title, ".zip") {
		t.Fatalf("unhelpful truncated caption %q (width %.0f)", title, measure.Width)
	}
}
