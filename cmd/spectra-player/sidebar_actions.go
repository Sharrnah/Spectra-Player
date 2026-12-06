package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func sidebarLabel(text string, bold bool) *widget.Label {
	label := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: bold})
	label.Truncation = fyne.TextTruncateEllipsis
	return label
}

func sidebarIntro(title, purpose string, action fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(
		container.NewBorder(nil, nil, nil, action, sidebarLabel(title, true)),
		sidebarLabel(purpose, false),
	)
}

func sidebarEmpty(label *widget.Label) fyne.CanvasObject {
	// Center the text within the width imposed by the sidebar, not within the
	// label's minimum size (an ellipsis label only asks for two characters).
	label.Alignment = fyne.TextAlignCenter
	return container.NewVBox(label)
}

func sidebarSetLabel(label *widget.Label, text string) {
	label.SetText(text)
	if text == "" {
		label.Hide()
	} else {
		label.Show()
	}
}

func sidebarMenu(win fyne.Window, label string, items func() []*fyne.MenuItem) *widget.Button {
	var trigger *widget.Button
	trigger = widget.NewButtonWithIcon(label, theme.MoreHorizontalIcon(), func() {
		// Rebuild at tap time: selection, scan and queue state can change while
		// the user is in another pane. No stale actions stay enabled.
		popup := widget.NewPopUpMenu(fyne.NewMenu(label, items()...), win.Canvas())
		popup.ShowAtRelativePosition(fyne.NewPos(trigger.Size().Width-popup.MinSize().Width, trigger.Size().Height), trigger)
	})
	trigger.Importance = widget.LowImportance
	return trigger
}

func sidebarAction(label string, enabled bool, fn func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(label, fn)
	item.Disabled = !enabled
	return item
}

func sidebarBool(itemName string, get func() bool, set func(bool)) *fyne.MenuItem {
	item := fyne.NewMenuItem(itemName, func() { set(!get()) })
	item.Checked = get()
	return item
}

func sidebarEnable(control fyne.Disableable, enabled bool) {
	if enabled {
		control.Enable()
	} else {
		control.Disable()
	}
}
