package main

import (
	"testing"
	"time"

	"example.local/spectra-player/internal/nativevisual"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestRandomTransitionMenuPersistsSelection(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)
	win := app.NewWindow("Player")
	prefs := app.Preferences()
	selected := nativevisual.Dissolve
	menu := transitionMenu(win, prefs, func(key string) string { return key }, func(style nativevisual.Transition) {
		selected = style
	})
	win.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu("Visuals", menu)))
	var random *fyne.MenuItem
	for _, item := range menu.ChildMenu.Items {
		if item.Label == "Zufällig" {
			random = item
		}
	}
	if random == nil {
		t.Fatal("random not available")
	}
	random.Action()
	if !random.Checked || preferredTransition(prefs) != nativevisual.Random || selected != nativevisual.Random {
		t.Fatal("random choice not applied and persisted")
	}
	restored := transitionMenu(win, prefs, func(key string) string { return key }, func(nativevisual.Transition) {})
	for _, item := range restored.ChildMenu.Items {
		if item.Checked != (item.Label == "Zufällig") {
			t.Fatalf("unexpected check after restoring: %q, %t", item.Label, item.Checked)
		}
	}
}

func TestFreshVisualPreferencesAndExplicitOverrides(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("Player")
	prefs := a.Preferences()
	e := newEffects(win, prefs, func(key string) string { return key }, nil, nil)
	if got := preferredTransition(prefs); got != nativevisual.Random {
		t.Fatalf("fresh transition = %v, want Random", got)
	}
	menu := e.rotationMenu()
	if e.rotation.delay != 30*time.Second || !menu.ChildMenu.Items[2].Checked {
		t.Fatalf("fresh rotation = %v, want checked 30s", e.rotation.delay)
	}
	prefs.SetInt(effectIntervalPreference, 0)
	prefs.SetString(transitionPreference, "wipe")
	menu = e.rotationMenu()
	if e.rotation.delay != 0 || !menu.ChildMenu.Items[0].Checked {
		t.Fatal("saved manual switching overridden")
	}
	if got := preferredTransition(prefs); got != nativevisual.SoftWipe {
		t.Fatalf("saved transition = %v, want SoftWipe", got)
	}
}
