package main

import (
	"example.local/spectra-player/internal/i18n"
	"fyne.io/fyne/v2"
)

func languageMenu(loc i18n.Localizer, changeLanguage func(string)) *fyne.Menu {
	options := i18n.Languages()
	items := make([]*fyne.MenuItem, 0, len(options))
	for _, option := range options {
		item := fyne.NewMenuItem(option.Name, func() { changeLanguage(option.Code) })
		item.Checked = option.Code == loc.Language
		items = append(items, item)
	}
	return fyne.NewMenu(loc.T("Sprache"), items...)
}
