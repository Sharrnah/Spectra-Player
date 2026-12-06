package main

import (
	"errors"
	"slices"
	"testing"

	"example.local/spectra-player/internal/spectrapack"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func demoPack(name string) spectrapack.Pack {
	return spectrapack.Pack{Name: name, Effects: []spectrapack.Effect{
		{Name: "One", Source: "red"}, {Name: "Two", Source: "blue"},
	}}
}

func TestCatalogMigrationAndRoundTripSelectsOnlyOptedInAvailablePacks(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	prefs := a.Preferences()
	prefs.SetString("last-pack", "winter")
	prefs.SetString("pack-effect", "Two")
	c := readPackCatalog(prefs)
	if len(c.Packs) != 1 || c.Packs[0].Effect != "Two" || c.Mix {
		t.Fatalf("migration: %+v", c)
	}
	c.remember("night", "Night")
	c.remember("phase", "Phase")
	if c.nextSelectedPack("winter") != "" {
		t.Fatal("local rotation should be default")
	}
	c.Mix = true
	c.Packs[1].Exclude = true
	c.Packs[2].unavailable = true
	if c.nextSelectedPack("winter") != "" || c.nextSelectedPack("night") != "winter" {
		t.Fatal("automatic rotation ignored eligibility")
	}
	c.Packs[2].unavailable = false
	if c.nextSelectedPack("winter") != "phase" || c.nextSelectedPack("phase") != "winter" {
		t.Fatal("round-robin pack order did not wrap")
	}
	c.save(prefs)
	got := readPackCatalog(prefs)
	if !got.Mix || !got.Packs[1].Exclude || got.Packs[0].Effect != "Two" {
		t.Fatalf("restore: %+v", got)
	}
	got.remember("./winter", "Winter")
	if len(got.Packs) != 3 || got.Packs[0].Name != "Winter" {
		t.Fatal("same source path should not be listed twice")
	}
}

func TestPackShelfRemembersManualEffectAndAddsRestOfDropWithoutSwitching(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := newTestEffects(nil, a.Preferences(), func(key string) string { return key }, nil)
	e.finishPack(demoPack("Winter"), "winter", false)
	e.selectEffect("Two")
	e.pending = packLoad{path: "night", shelfOnly: true}
	e.completePack(0, demoPack("Night"), "night", false, false, nil)
	if len(e.catalog.Packs) != 2 || e.activePath != "winter" || e.selected != "Two" {
		t.Fatal("additional drop changed active selection")
	}
	e.finishPack(demoPack("Night"), "night", false)
	e.activatePack(demoPack("Winter"), "winter", false, true)
	if e.selected != "One" || e.catalog.Packs[0].Effect != "Two" {
		t.Fatal("automatic visit should advance without replacing the manual choice")
	}
	e.finishPack(demoPack("Winter"), "winter", false)
	if e.selected != "Two" {
		t.Fatal("manual pack revisit should restore its last explicit effect")
	}
	e.pending = packLoad{path: "night", automatic: true}
	e.completePack(0, spectrapack.Pack{}, "night", false, false, errors.New("gone"))
	if e.activePath != "winter" || e.selected != "Two" || !e.catalog.Packs[1].unavailable {
		t.Fatal("unavailable pack interrupted current visual")
	}
	e.removePack("night")
	if len(e.catalog.Packs) != 1 || e.activePath != "winter" {
		t.Fatal("removing inactive pack changed current visual")
	}
	e.removePack("winter")
	if len(e.catalog.Packs) != 0 || !e.levels || e.prefs.String("last-pack") != "" {
		t.Fatal("removing final pack did not return to bars")
	}
}

func TestPackPopupShowsSelectionAndSavesScope(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("Effects")
	win.Resize(fyne.NewSize(800, 640))
	e := newTestEffects(win, a.Preferences(), func(key string) string { return key }, nil)
	win.SetContent(widget.NewLabel("Visuals"))
	e.finishPack(demoPack("Winter"), "winter", false)
	e.finishPack(demoPack("Night"), "night", false)
	e.showPacks()
	overlay := win.Canvas().Overlays().Top()
	if overlay == nil {
		t.Fatal("pack manager did not open")
	}
	var texts []string
	var scope *widget.Check
	seen := make(map[fyne.CanvasObject]bool)
	var visit func(fyne.CanvasObject)
	visit = func(o fyne.CanvasObject) {
		if seen[o] {
			return
		}
		seen[o] = true
		switch v := o.(type) {
		case *fyne.Container:
			for _, child := range v.Objects {
				visit(child)
			}
		case *widget.Button:
			texts = append(texts, v.Text)
		case *widget.Check:
			if v.Text == "Zwischen ausgewählten Packs wechseln" {
				scope = v
			}
		case fyne.Widget:
			for _, child := range test.WidgetRenderer(v).Objects() {
				visit(child)
			}
		}
	}
	visit(overlay)
	if scope == nil || scope.Checked || !slices.Contains(texts, "Pack hinzufügen") {
		t.Fatalf("scope and add affordance missing: %v", texts)
	}
	test.Tap(scope)
	if !readPackCatalog(a.Preferences()).Mix {
		t.Fatal("scope checkbox did not save")
	}
}
