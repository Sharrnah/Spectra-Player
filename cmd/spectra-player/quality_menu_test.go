package main

import (
	"testing"

	"example.local/spectra-player/internal/nativevisual"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestQualityPreference(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Player")
	p := a.Preferences()
	tr := func(s string) string { return s }
	var applied nativevisual.Quality
	menu := qualityMenu(w, p, tr, func(q nativevisual.Quality) { applied = q })
	w.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu("Visuals", menu.item)))
	opts := menu.item.ChildMenu.Items
	if len(opts) != 4 || !opts[0].Checked || preferredQuality(p) != nativevisual.Standard {
		t.Fatal("default changed")
	}
	opts[2].Action()
	if applied != nativevisual.FullHD || preferredQuality(p) != applied {
		t.Fatal("Full HD did not apply and persist")
	}
	restored := qualityMenu(w, p, tr, func(nativevisual.Quality) {})
	for i, item := range restored.item.ChildMenu.Items {
		if item.Checked != (i == 2) {
			t.Errorf("wrong restored choice: %q", item.Label)
		}
	}
	p.SetInt(qualityPreference, 987654)
	if preferredQuality(p) != nativevisual.Standard {
		t.Fatal("invalid setting should not increase GPU load")
	}
}
