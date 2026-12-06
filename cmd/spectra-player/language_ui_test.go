package main

import (
	"testing"

	"example.local/spectra-player/internal/i18n"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

func TestLanguageMenuSelectsCanonicalLocale(t *testing.T) {
	loc := i18n.New("zh-TW")
	var selected string
	menu := languageMenu(loc, func(code string) { selected = code })
	if menu.Label != "語言" || len(menu.Items) != 6 {
		t.Fatalf("unexpected menu title or size: %q / %d", menu.Label, len(menu.Items))
	}
	for i, want := range i18n.Languages() {
		item := menu.Items[i]
		if item.Label != want.Name || item.Checked != (want.Code == i18n.ChineseTraditional) {
			t.Errorf("unexpected menu item: %q, checked %v", item.Label, item.Checked)
		}
		item.Action()
		if selected != want.Code {
			t.Errorf("selected locale %q; want %q", selected, want.Code)
		}
	}
}

func TestQuitCommandKeepsLocalizedLabelShortcutAndCallback(t *testing.T) {
	for _, language := range i18n.Languages() {
		loc := i18n.New(language.Code)
		closeCount := 0
		item := quitCommand(loc.T("Beenden"), fyne.KeyModifierControl, func() { closeCount++ })
		shortcut, ok := item.Shortcut.(*desktop.CustomShortcut)
		if !item.IsQuit || item.Label != loc.T("Beenden") || !ok ||
			shortcut.KeyName != fyne.KeyQ || shortcut.Modifier != fyne.KeyModifierControl {
			t.Fatalf("invalid quit item for %s: %#v", language.Code, item)
		}
		item.Action()
		if closeCount != 1 {
			t.Fatalf("quit did not close the window for %s", language.Code)
		}
	}
}
