package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"example.local/spectra-player/internal/spectrapack"
	"fyne.io/fyne/v2/test"
)

func TestPackScopeAndStartupSelection(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := newTestEffects(nil, a.Preferences(), func(s string) string { return s }, nil)
	if e.acceptFrame(0) || len(e.names) != 0 || e.canChooseEffect() {
		t.Fatal("startup exposes a provisional shader")
	}
	e.startup("")
	if !e.acceptFrame(0) || len(e.names) != 0 || e.canChooseEffect() {
		t.Fatal("neutral view must not be a selectable effect")
	}

	e.prefs.SetString("pack-effect", "missing saved effect")
	pack := spectrapack.Pack{Name: "PHASEFIELD", Effects: []spectrapack.Effect{
		{Name: "Stellar Engine", Source: "red"},
		{Name: "Chromatic Rift", Source: "blue"},
	}}
	e.finishPack(pack, "phasefield.zip", true)
	old := e.pack
	if !reflect.DeepEqual(e.names, []string{"Stellar Engine", "Chromatic Rift"}) || e.selected != "Stellar Engine" {
		t.Fatalf("expected only unsuffixed authored names and safe first selection, got %v / %s", e.names, e.selected)
	}
	if e.acceptFrame(0) || !e.acceptFrame(old) {
		t.Fatal("neutral frame leaked into imported pack")
	}

	e.prefs.SetString("pack-effect", "Chromatic Rift")
	e.finishPack(pack, "phasefield.zip", true)
	if e.selected != "Chromatic Rift" || e.acceptFrame(old) {
		t.Fatal("restore did not select the saved shader or ignored previous pack scope")
	}
	if e.rejectEffect(old, "Chromatic Rift", "") {
		t.Fatal("stale render failure affected a new pack")
	}
	if !e.rejectEffect(e.pack, "Chromatic Rift", "") || e.selected != "Stellar Engine" {
		t.Fatal("failed initial shader did not try another effect from the same pack")
	}
	if !e.rejectEffect(e.pack, "Stellar Engine", "") || e.selected != "" || e.levels {
		t.Fatal("pack must settle without unrelated fallback if all its effects fail")
	}
	old = e.pack
	e.unloadPack()
	if e.acceptFrame(old) || !e.acceptFrame(0) || e.prefs.String("last-pack") != "" || e.canChooseEffect() {
		t.Fatal("closing a pack did not return to neutral levels")
	}
	e.finishPack(pack, "phasefield.zip", false)
	if e.pack <= old || e.acceptFrame(old) || e.acceptFrame(0) {
		t.Fatal("opening after unload reused an old frame scope")
	}
}

func TestPackPickerCommitsDirectoryOnlyAfterSuccessfulImport(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("Player")
	e := newEffects(win, a.Preferences(), func(s string) string { return s }, nil, &errorDialogs{window: win, tr: func(s string) string { return s }})
	first := filepath.Join(t.TempDir(), "old", "old.zip")
	pack := spectrapack.Pack{Name: "Original", Effects: []spectrapack.Effect{{Name: "Original effect", Source: "red"}}}
	e.completePack(0, pack, first, false, true, nil)
	id := e.pack
	e.acceptFrame(id)

	next := filepath.Join(t.TempDir(), "new", "Pack folder")
	e.completePack(0, spectrapack.Pack{}, next, false, true, errors.New("bad pack"))
	if e.pack != id || !e.ready || e.selected != "Original effect" || e.prefs.String("last-pack") != first ||
		e.prefs.String(pickShaderPack.preferenceKey()) != filepath.Dir(first) {
		t.Fatal("a failed folder import replaced the active pack or picker location")
	}
	e.completePack(0, pack, next, false, true, nil)
	if e.pack == id || e.prefs.String("last-pack") != next ||
		e.prefs.String(pickShaderPack.preferenceKey()) != filepath.Dir(next) {
		t.Fatal("validated folder path and picker location were not remembered")
	}
}
