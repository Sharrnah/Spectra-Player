package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

func command(label string, key fyne.KeyName, modifier fyne.KeyModifier, action func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(label, action)
	item.Shortcut = &desktop.CustomShortcut{KeyName: key, Modifier: modifier}
	return item
}

// quitCommand supplies Fyne's expected final File item so the desktop driver
// doesn't append its own OS-localized Quit entry.
func quitCommand(label string, modifier fyne.KeyModifier, closeWindow func()) *fyne.MenuItem {
	item := command(label, fyne.KeyQ, modifier, closeWindow)
	item.IsQuit = true
	return item
}
