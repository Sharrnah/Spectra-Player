package main

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func (e *effectsUI) updatePackButton() {
	if len(e.catalog.Packs) == 0 {
		e.loadButton.SetText(e.translate("Pack laden"))
		e.loadButton.SetIcon(theme.FolderOpenIcon())
		return
	}
	e.loadButton.SetText(e.translate("Packs"))
	e.loadButton.SetIcon(theme.MenuDropDownIcon())
}

func (e *effectsUI) setMix(value bool) {
	e.catalog.Mix = value
	e.rotation.reset()
	e.persistCatalog()
}

func (e *effectsUI) setPackParticipation(path string, value bool) {
	if i := e.catalog.index(path); i >= 0 {
		e.catalog.Packs[i].Exclude = !value
		e.rotation.reset()
		e.persistCatalog()
	}
}

func (e *effectsUI) rotationScopeMenu() *fyne.MenuItem {
	item := fyne.NewMenuItem(e.translate("Packs für Auto-Wechsel …"), e.showPacks)
	return item
}

func (e *effectsUI) showPacks() {
	if e.loading || e.window == nil {
		return
	}
	if len(e.catalog.Packs) == 0 {
		e.choosePack()
		return
	}
	var popup *widget.PopUp
	rows := container.NewVBox()
	scroll := container.NewVScroll(rows)
	canvasSize := e.window.Canvas().Size()
	width := min(float32(540), max(float32(305), canvasSize.Width-84))
	// Start at the viewport minimum; fill it from the measured rows once
	// the surrounding controls have contributed their true minimum size.
	scroll.SetMinSize(fyne.NewSize(width, 0))
	add := widget.NewButtonWithIcon(e.translate("Pack hinzufügen"), theme.ContentAddIcon(), func() {
		popup.Hide()
		e.choosePack()
	})
	mix := widget.NewCheck(e.translate("Zwischen ausgewählten Packs wechseln"), nil)
	mix.SetChecked(e.catalog.Mix)
	help := widget.NewLabel("")
	help.Wrapping = fyne.TextWrapWord
	help.SizeName = theme.SizeNameCaptionText
	var refresh func()
	refresh = func() {
		rows.Objects = nil
		selected := 0
		duplicate := make(map[string]int)
		for _, pack := range e.catalog.Packs {
			duplicate[pack.displayName()]++
			if !pack.Exclude && !pack.unavailable {
				selected++
			}
		}
		if e.catalog.Mix && selected == 0 {
			help.SetText(e.translate("Kein Pack ausgewählt. Der Auto-Wechsel pausiert."))
		} else if e.catalog.Mix {
			help.SetText(fmt.Sprintf(e.translate("Für den Auto-Wechsel ausgewählt: %d"), selected))
		} else {
			help.SetText(e.translate("Auto-Wechsel bleibt im aktiven Pack."))
		}
		for i, pack := range e.catalog.Packs {
			path := pack.Path
			icon := theme.FolderIcon()
			if packPathKey(path) == packPathKey(e.activePath) {
				icon = theme.ConfirmIcon()
			}
			if pack.unavailable {
				icon = theme.WarningIcon()
			}
			name := pack.displayName()
			remove := widget.NewButton(e.translate("Entfernen"), func() {
				e.removePack(path)
				if e.loading || len(e.catalog.Packs) == 0 {
					popup.Hide()
					return
				}
				refresh()
			})
			remove.Importance = widget.LowImportance
			inRotation := widget.NewCheck("", nil)
			inRotation.SetChecked(!pack.Exclude)
			context := filepath.Base(path)
			if duplicate[name] > 1 {
				context = filepath.Join(filepath.Base(filepath.Dir(path)), context)
			}
			if pack.unavailable {
				context = joinContext(e.translate("Nicht verfügbar"), context)
			}
			budget := width - remove.MinSize().Width - theme.IconInlineSize() - 6*theme.Padding()
			if e.catalog.Mix {
				budget -= inRotation.MinSize().Width + theme.Padding()
			}
			activate := widget.NewButtonWithIcon(fitPackRow(name, context, budget), icon, func() {
				popup.Hide()
				if packPathKey(path) != packPathKey(e.activePath) || pack.unavailable {
					e.loadPack(path, false, false)
				}
			})
			activate.Alignment = widget.ButtonAlignLeading
			activate.Importance = widget.LowImportance
			inRotation.OnChanged = func(value bool) {
				e.setPackParticipation(path, value)
				// Leave focus on the checkbox by updating only the count.
				n := 0
				for _, item := range e.catalog.Packs {
					if !item.Exclude && !item.unavailable {
						n++
					}
				}
				if n == 0 {
					help.SetText(e.translate("Kein Pack ausgewählt. Der Auto-Wechsel pausiert."))
				} else {
					help.SetText(fmt.Sprintf(e.translate("Für den Auto-Wechsel ausgewählt: %d"), n))
				}
			}
			if !e.catalog.Mix {
				inRotation.Hide()
			}
			row := container.NewBorder(nil, nil, inRotation, remove, activate)
			rows.Add(row)
			if i < len(e.catalog.Packs)-1 {
				rows.Add(widget.NewSeparator())
			}
		}
		chrome := popup.MinSize().Height - scroll.MinSize().Height
		height := packListHeight(rows.MinSize().Height, e.window.Canvas().Size().Height, chrome)
		scroll.SetMinSize(fyne.NewSize(width, height))
		rows.Refresh()
		popup.Refresh()
	}
	mix.OnChanged = func(value bool) {
		e.setMix(value)
		refresh()
	}
	popup = newUtilityPopup(e.window, e.translate("Effekt-Packs"), e.translate("Schließen"),
		container.NewBorder(container.NewVBox(mix, help), container.NewCenter(add), nil, nil, scroll))
	refresh()
	popup.Show()
}

func packListHeight(content, canvas, chrome float32) float32 {
	// Leave room for the title, scope controls, footer and backdrop. Use a
	// scrollbar only when the actual rows exceed what the window can show.
	return min(content, max(0, canvas-chrome-4*theme.Padding()))
}

func fitPackRow(name, source string, maxWidth float32) string {
	style := fyne.TextStyle{Bold: true}
	measure := func(value string) float32 { return fyne.MeasureText(value, theme.TextSize(), style).Width }
	if full := joinContext(name, source); measure(full) <= maxWidth {
		return full
	}
	// Keep both identifiers useful when space is tight. Keep the end of the
	// filename so ZIP extensions and distinguishing suffixes stay visible.
	space := maxWidth - measure(" · ")
	name = truncatePackPart(name, max(0, space*.56), false, measure)
	source = truncatePackPart(source, max(0, space-measure(name)), true, measure)
	return joinContext(name, source)
}

func truncatePackPart(value string, budget float32, tail bool, measure func(string) float32) string {
	if measure(value) <= budget {
		return value
	}
	if measure("…") > budget {
		return ""
	}
	runes := []rune(value)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		part := string(runes[:mid]) + "…"
		if tail {
			part = "…" + string(runes[len(runes)-mid:])
		}
		if measure(part) <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if tail {
		return "…" + string(runes[len(runes)-lo:])
	}
	return string(runes[:lo]) + "…"
}
