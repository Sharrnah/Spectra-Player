package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/savedlists"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type playlistsUI struct {
	win              fyne.Window
	queue            *queueUI
	tr               func(string) string
	data             savedlists.Library
	names            []string
	selected         string
	selectedTracks   []string
	selectedTrack    int
	list             *widget.List
	details          *widget.List
	status           *widget.Label
	emptyHelp        fyne.CanvasObject
	detailsHint      fyne.CanvasObject
	detailsHintLabel *widget.Label
	trackCount       *widget.Label
	playButton       *widget.Button
	addButton        *widget.Button
	editMenu         *widget.Button
	content          *fyne.Container

	// Query the current library snapshot, not an earlier cached method value.
	librarySearch func(string) []medialib.Track
	editor        *playlistEditor
}

const savedListKey = "named-playlists-v1"

func newSavedLists(win fyne.Window, q *queueUI, tr func(string) string) *playlistsUI {
	p := &playlistsUI{win: win, queue: q, tr: tr, selectedTrack: -1}
	if s := q.prefs.String(savedListKey); s != "" {
		_ = json.Unmarshal([]byte(s), &p.data)
	}
	return p
}

func (p *playlistsUI) panel() fyne.CanvasObject {
	t := p.tr
	p.names = p.data.Names()
	p.status = sidebarLabel("", false)
	p.status.Hide()
	p.trackCount = sidebarLabel("", false)
	p.emptyHelp = sidebarEmpty(sidebarLabel(t("Erstelle eine Playlist oder speichere die Warteschlange."), false))
	p.detailsHintLabel = sidebarLabel("", false)
	p.detailsHint = sidebarEmpty(p.detailsHintLabel)
	createLabel := func() fyne.CanvasObject { return sidebarLabel("", false) }
	p.list = widget.NewList(func() int { return len(p.names) }, createLabel, func(i widget.ListItemID, obj fyne.CanvasObject) {
		if i >= 0 && i < len(p.names) {
			obj.(*widget.Label).SetText(p.names[i])
		}
	})
	p.details = widget.NewList(func() int { return len(p.selectedTracks) }, func() fyne.CanvasObject {
		return newPlaylistTrackRow(p)
	}, func(i widget.ListItemID, obj fyne.CanvasObject) {
		obj.(*playlistTrackRow).bind(i)
	})
	p.details.OnSelected = func(i widget.ListItemID) {
		p.selectedTrack = i
		p.updatePlayButton()
		p.setStatus("")
	}
	p.details.OnUnselected = func(i widget.ListItemID) {
		if p.selectedTrack == i {
			p.selectedTrack = -1
			p.updatePlayButton()
		}
	}
	p.list.OnSelected = func(i widget.ListItemID) {
		if i < 0 || i >= len(p.names) {
			return
		}
		p.clearTrackSelection()
		p.selected = p.names[i]
		p.selectedTracks, _ = p.data.Tracks(p.selected)
		p.setStatus("")
		p.refreshSelection()
		p.details.ScrollToTop()
	}
	p.list.OnUnselected = func(i widget.ListItemID) {
		if i >= 0 && i < len(p.names) && p.names[i] == p.selected {
			p.clearTrackSelection()
			p.selected, p.selectedTracks = "", nil
			p.refreshSelection()
		}
	}
	create := sidebarMenu(p.win, t("Erstellen"), p.createItems)
	p.playButton = widget.NewButtonWithIcon(t("Abspielen"), theme.MediaPlayIcon(), p.playSelected)
	p.addButton = widget.NewButton(t("Zur Warteschlange"), func() {
		tracks, ok := p.data.Tracks(p.selected)
		if !ok {
			return
		}
		n := p.queue.appendTracks(tracks, false)
		p.setStatus(fmt.Sprintf(t("%d Titel zur Warteschlange hinzugefügt."), n))
	})
	p.editMenu = sidebarMenu(p.win, t("Bearbeiten"), p.editItems)
	p.refreshSelection()
	split := container.NewVSplit(p.list, container.NewBorder(p.trackCount, nil, nil, nil, container.NewStack(p.details, p.detailsHint)))
	split.Offset = .43
	body := container.NewStack(split, p.emptyHelp)
	p.content = container.NewBorder(
		sidebarIntro(t("Gespeicherte Listen"), t("Titellisten für später aufheben."), create),
		container.NewVBox(p.status, container.NewBorder(nil, nil, nil, p.editMenu, container.NewGridWithColumns(2, p.playButton, p.addButton))),
		nil, nil, body,
	)
	return p.content
}

func (p *playlistsUI) refreshSelection() {
	p.details.Refresh()
	if len(p.names) == 0 {
		p.emptyHelp.Show()
	} else {
		p.emptyHelp.Hide()
	}
	switch {
	case p.selected == "" && len(p.names) > 0:
		p.detailsHintLabel.SetText(p.tr("Wähle eine Playlist für ihre Titel."))
		p.detailsHint.Show()
	case p.selected != "" && len(p.selectedTracks) == 0:
		p.detailsHintLabel.SetText(p.tr("Noch keine Titel. Wähle „Bearbeiten“."))
		p.detailsHint.Show()
	default:
		p.detailsHint.Hide()
	}
	if p.selected == "" {
		sidebarSetLabel(p.trackCount, "")
	} else {
		sidebarSetLabel(p.trackCount, fmt.Sprintf(p.tr("%d Titel"), len(p.selectedTracks)))
	}
	p.updatePlayButton()
	sidebarEnable(p.addButton, len(p.selectedTracks) > 0)
	sidebarEnable(p.editMenu, p.selected != "")
	if p.content != nil {
		p.content.Refresh()
	}
}

func (p *playlistsUI) validTrack(index int) bool {
	return index >= 0 && index < len(p.selectedTracks)
}

func (p *playlistsUI) clearTrackSelection() {
	p.selectedTrack = -1
	p.details.UnselectAll()
}

func (p *playlistsUI) updatePlayButton() {
	label := "Abspielen"
	if p.validTrack(p.selectedTrack) {
		label = "Ab hier"
	}
	p.playButton.SetText(p.tr(label))
	sidebarEnable(p.playButton, len(p.selectedTracks) > 0)
}

func (p *playlistsUI) setStatus(message string) {
	sidebarSetLabel(p.status, message)
	if p.content != nil {
		p.content.Refresh()
	}
}

func (p *playlistsUI) createItems() []*fyne.MenuItem {
	t := p.tr
	return []*fyne.MenuItem{
		fyne.NewMenuItem(t("Neue Playlist"), p.createEmpty),
		sidebarAction(t("Queue speichern"), len(p.queue.data.Tracks) > 0, p.saveFromQueue),
	}
}

func (p *playlistsUI) createEmpty() {
	p.askName(p.tr("Neue Playlist"), "", func(name string) error {
		if err := p.data.Save(name, nil); err != nil {
			return err
		}
		p.refresh(strings.Join(strings.Fields(name), " "))
		return nil
	})
}

// addTrackItems captures the chosen tracks and reports status in the invoking pane.
func (p *playlistsUI) addTrackItems(paths []string, report func(string)) []*fyne.MenuItem {
	t := p.tr
	items := []*fyne.MenuItem{fyne.NewMenuItem(t("Neue Playlist …"), func() {
		p.askName(t("Neue Playlist"), "", func(name string) error {
			if err := p.data.Save(name, paths); err != nil {
				return err
			}
			name = strings.Join(strings.Fields(name), " ")
			p.refresh(name)
			report(fmt.Sprintf(t("Zu „%s“ hinzugefügt."), name))
			return nil
		})
	})}
	names := p.data.Names()
	if len(names) != 0 {
		items = append(items, fyne.NewMenuItemSeparator())
	}
	for _, name := range names {
		items = append(items, fyne.NewMenuItem(name, func() {
			added, err := p.data.AppendTracks(name, paths)
			switch {
			case err != nil:
				dialog.ShowError(err, p.win)
			case added > 0:
				p.refresh(p.selected)
				report(fmt.Sprintf(t("Zu „%s“ hinzugefügt."), name))
			default:
				report(fmt.Sprintf(t("Bereits in „%s“ enthalten."), name))
			}
		}))
	}
	return items
}

func (p *playlistsUI) editItems() []*fyne.MenuItem {
	t := p.tr
	return []*fyne.MenuItem{
		sidebarAction(t("Titel bearbeiten …"), p.selected != "", p.editSelectedTracks),
		sidebarAction(t("Umbenennen"), p.selected != "", p.renameSelected),
		sidebarAction(t("Mit Warteschlange aktualisieren"), p.selected != "" && len(p.queue.data.Tracks) > 0, p.replaceSelected),
		sidebarAction(t("Playlist entfernen"), p.selected != "", p.removeSelected),
	}
}

func (p *playlistsUI) saveFromQueue() {
	t := p.tr
	if len(p.queue.data.Tracks) == 0 {
		p.setStatus(t("Noch keine Titel zum Speichern."))
		return
	}
	p.askName(t("Neue Playlist"), "", func(name string) error {
		if err := p.data.Save(name, p.queue.data.Tracks); err != nil {
			return err
		}
		p.refresh(strings.Join(strings.Fields(name), " "))
		return nil
	})
}

func (p *playlistsUI) renameSelected() {
	old := p.selected
	if old == "" {
		return
	}
	p.askName(p.tr("Playlist umbenennen"), old, func(name string) error {
		if err := p.data.Rename(old, name); err != nil {
			return err
		}
		p.refresh(strings.Join(strings.Fields(name), " "))
		return nil
	})
}

func (p *playlistsUI) removeSelected() {
	t, name := p.tr, p.selected
	if name == "" {
		return
	}
	confirm(t("Playlist entfernen"), t("Es werden keine Musikdateien gelöscht."), p.win, t, func() {
		if err := p.data.Remove(name); err != nil {
			dialog.ShowError(err, p.win)
			return
		}
		p.refresh("")
	})
}

func (p *playlistsUI) replaceSelected() {
	t, name := p.tr, p.selected
	tracks := append([]string(nil), p.queue.data.Tracks...)
	if name == "" || len(tracks) == 0 {
		return
	}
	confirm(t("Playlist aktualisieren"), t("Die gespeicherte Titelliste wird durch die aktuelle Warteschlange ersetzt."), p.win, t, func() {
		if err := p.data.Replace(name, tracks); err != nil {
			dialog.ShowError(err, p.win)
			return
		}
		p.refresh(name)
	})
}

func (p *playlistsUI) playSelected() {
	p.playFrom(max(p.selectedTrack, 0))
}

func (p *playlistsUI) playFrom(index int) {
	t := p.tr
	tracks, ok := p.data.Tracks(p.selected)
	if !ok || index < 0 || index >= len(tracks) {
		return
	}
	q := p.queue
	apply := func() {
		if err := q.startPlaylist(tracks, index); err != nil {
			p.setStatus(fmt.Sprintf(t("Datei nicht abspielbar: %s"), filepath.Base(tracks[index])))
			return
		}
		p.setStatus("")
	}
	if len(q.data.Tracks) > 0 {
		confirm(t("Warteschlange ersetzen"), t("Die gespeicherte Playlist ersetzt die aktuelle Warteschlange."), p.win, t, apply)
	} else {
		apply()
	}
}

func confirm(title, body string, w fyne.Window, tr func(string) string, apply func()) {
	d := dialog.NewConfirm(title, body, func(yes bool) {
		if yes {
			apply()
		}
	}, w)
	d.SetConfirmText(tr("Bestätigen"))
	d.SetDismissText(tr("Abbrechen"))
	d.Show()
}
func (p *playlistsUI) askName(title, current string, apply func(string) error) {
	name := widget.NewEntry()
	name.SetText(current)
	d := dialog.NewForm(title, p.tr("Speichern"), p.tr("Abbrechen"), []*widget.FormItem{widget.NewFormItem(p.tr("Name"), name)}, func(ok bool) {
		if ok {
			if err := apply(name.Text); err != nil {
				dialog.ShowError(fmt.Errorf("%s: %w", p.tr("Playlist konnte nicht gespeichert werden"), err), p.win)
			}
		}
	}, p.win)
	d.Show()
	p.win.Canvas().Focus(name)
}
func (p *playlistsUI) refresh(preferred string) {
	p.names = p.data.Names()
	p.clearTrackSelection()
	p.selected = ""
	p.selectedTracks = nil
	p.list.UnselectAll()
	p.list.Refresh()
	p.setStatus("")
	p.refreshSelection()
	if preferred != "" {
		for i, name := range p.names {
			if name == preferred {
				p.list.Select(i)
				break
			}
		}
	}
	if data, err := json.Marshal(p.data); err == nil {
		p.queue.prefs.SetString(savedListKey, string(data))
	}
}
