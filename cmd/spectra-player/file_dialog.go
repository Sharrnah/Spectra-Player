package main

import (
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

type pickerPurpose string

const (
	pickAudio       pickerPurpose = "audio"
	pickMusicFolder pickerPurpose = "music-folder"
	pickM3UImport   pickerPurpose = "m3u-import"
	pickM3UExport   pickerPurpose = "m3u-export"
	pickShaderPack  pickerPurpose = "shader-pack"
)

func (p pickerPurpose) preferenceKey() string { return "picker-directory-v1-" + string(p) }

// Confirmed picks update this preference, never opening or dismissing a dialog.
func (p pickerPurpose) remember(prefs fyne.Preferences, dir string) {
	if filepath.IsAbs(dir) {
		prefs.SetString(p.preferenceKey(), filepath.Clean(dir))
	}
}

func (p pickerPurpose) startingLocation(prefs fyne.Preferences, fallback string) fyne.ListableURI {
	for _, path := range []string{prefs.String(p.preferenceKey()), fallback} {
		if !filepath.IsAbs(path) {
			continue
		}
		dir, err := storage.ListerForURI(storage.NewFileURI(path))
		if err == nil {
			return dir
		}
	}
	return nil
}

// showFileDialog gives Fyne's in-window picker room for browsing without
// touching the sizing of OS-provided pickers. Use the current canvas size so
// the picker fits the player even after the player window has been resized.
func showFileDialog(picker *dialog.FileDialog, parent fyne.Window, prefs fyne.Preferences, purpose pickerPurpose) {
	// Fyne otherwise remembers the last folder visited by any picker, even
	// when the user cancels. Start in a known location for this purpose.
	home, _ := os.UserHomeDir()
	if dir := purpose.startingLocation(prefs, home); dir != nil {
		picker.SetLocation(dir)
	}
	if size := fileDialogSize(parent.Canvas().Size()); !size.IsZero() {
		picker.Resize(size)
	}
	picker.Show()
}

func fileDialogSize(canvas fyne.Size) fyne.Size {
	if canvas.Width <= 0 || canvas.Height <= 0 {
		return fyne.Size{}
	}
	// Leave equal space on both sides when Fyne centers the popup. For
	// very small windows, Fyne applies its own content and canvas limits.
	const fraction = 0.90
	return fyne.NewSize(canvas.Width*fraction, canvas.Height*fraction)
}
