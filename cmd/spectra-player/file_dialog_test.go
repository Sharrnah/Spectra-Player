package main

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestFileDialogSizeFitsCurrentCanvas(t *testing.T) {
	tests := []struct {
		name   string
		canvas fyne.Size
		want   fyne.Size
	}{
		{"small", fyne.NewSize(600, 400), fyne.NewSize(540, 360)},
		{"expanded", fyne.NewSize(1200, 800), fyne.NewSize(1080, 720)},
		{"portrait", fyne.NewSize(500, 800), fyne.NewSize(450, 720)},
		{"unlaid out", fyne.NewSize(1200, 0), fyne.Size{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileDialogSize(tt.canvas); got != tt.want {
				t.Errorf("fileDialogSize(%v) = %v, want %v", tt.canvas, got, tt.want)
			}
		})
	}
}

func TestPickerLocationPerPurpose(t *testing.T) {
	prefs := test.NewApp().Preferences()
	home := t.TempDir()
	audio := t.TempDir()
	shaders := t.TempDir()
	requireLocation := func(p pickerPurpose, want string) {
		t.Helper()
		got := p.startingLocation(prefs, home)
		if got == nil || !storage.EqualURI(got, storage.NewFileURI(want)) {
			t.Fatalf("%s location = %v, want %s", p, got, want)
		}
	}
	pickAudio.remember(prefs, audio)
	pickShaderPack.remember(prefs, shaders)
	pickAudio.remember(prefs, "relative-location")

	requireLocation(pickAudio, audio)
	requireLocation(pickShaderPack, shaders)
	requireLocation(pickMusicFolder, home)
	requireLocation(pickM3UImport, home)
	requireLocation(pickM3UExport, home)
}

func TestPickerLocationUnavailableFallsBackWithoutForgetting(t *testing.T) {
	prefs := test.NewApp().Preferences()
	home := t.TempDir()
	dir := filepath.Join(home, "Music shelf")
	pickAudio.remember(prefs, dir)
	fallback := func() {
		t.Helper()
		got := pickAudio.startingLocation(prefs, home)
		if got == nil || !storage.EqualURI(got, storage.NewFileURI(home)) {
			t.Fatalf("unavailable directory should fall back to home, got %v", got)
		}
	}
	fallback()
	// A file at the remembered path is also not a valid directory.
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fallback()
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	got := pickAudio.startingLocation(prefs, home)
	if got == nil || !storage.EqualURI(got, storage.NewFileURI(dir)) {
		t.Fatalf("reconnected directory should be restored, got %v", got)
	}
}
