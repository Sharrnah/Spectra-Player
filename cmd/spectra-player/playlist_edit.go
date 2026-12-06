package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/playlist"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// playlistDraft is isolated from both savedlists.Library and the live queue.
// Only the explicit Save action commits it.
type playlistDraft struct {
	original []string
	tracks   []string
}

func newPlaylistDraft(tracks []string) playlistDraft {
	return playlistDraft{original: slices.Clone(tracks), tracks: slices.Clone(tracks)}
}

func (d *playlistDraft) dirty() bool      { return !slices.Equal(d.original, d.tracks) }
func (d *playlistDraft) valid(i int) bool { return i >= 0 && i < len(d.tracks) }

func (d *playlistDraft) move(from, to int) bool {
	if !d.valid(from) || !d.valid(to) || from == to {
		return false
	}
	track := d.tracks[from]
	if from < to {
		copy(d.tracks[from:to], d.tracks[from+1:to+1])
	} else {
		copy(d.tracks[to+1:from+1], d.tracks[to:from])
	}
	d.tracks[to] = track
	return true
}

func (d *playlistDraft) remove(i int) bool { return d.removeMany([]int{i}) }

func (d *playlistDraft) removeMany(indices []int) bool {
	remove := make(map[int]bool, len(indices))
	for _, i := range indices {
		if d.valid(i) {
			remove[i] = true
		}
	}
	if len(remove) == 0 {
		return false
	}
	i := 0
	d.tracks = slices.DeleteFunc(d.tracks, func(string) bool {
		selected := remove[i]
		i++
		return selected
	})
	return true
}

type playlistEditor struct {
	owner                  *playlistsUI
	name                   string
	draft                  playlistDraft
	selected               int
	revision               uint64
	pickerOpen             bool
	modal                  *dialog.CustomDialog
	list                   *trackList
	empty                  fyne.CanvasObject
	count                  *widget.Label
	notice                 *widget.Label
	up, down, remove, save *widget.Button
}

func (p *playlistsUI) editSelectedTracks() {
	if p.editor != nil {
		return
	}
	tracks, ok := p.data.Tracks(p.selected)
	if !ok {
		return
	}
	e := &playlistEditor{owner: p, name: p.selected, draft: newPlaylistDraft(tracks), selected: -1}
	p.editor = e
	e.show()
}

func (e *playlistEditor) active() bool { return e.owner.editor == e }

func (e *playlistEditor) show() {
	t := e.owner.tr
	e.list = newTrackList(func() int { return len(e.draft.tracks) }, func() fyne.CanvasObject {
		return newPlaylistEditorRow(e)
	}, func(i int, obj fyne.CanvasObject) {
		obj.(*playlistEditorRow).bind(i)
	}, func(i int) {
		e.selected = i
		e.refreshButtons()
	}, func() bool {
		return e.active() && !e.pickerOpen && e.owner.win.Canvas().Focused() == e.list
	}, e.removeSelected)

	e.empty = sidebarEmpty(sidebarLabel(t("Füge Dateien oder Titel aus deiner Bibliothek hinzu."), false))
	e.notice = sidebarLabel(t("Du kannst Dateien auch hierher ziehen."), false)
	e.count = sidebarLabel("", false)
	files := widget.NewButtonWithIcon(t("Datei hinzufügen"), theme.ContentAddIcon(), e.chooseFile)
	additions := container.NewHBox(files)
	if e.owner.librarySearch != nil {
		additions.Add(widget.NewButton(t("Aus Bibliothek …"), e.chooseLibrary))
	}

	e.up = widget.NewButtonWithIcon(t("Nach oben verschieben"), theme.MoveUpIcon(), func() { e.move(-1) })
	e.down = widget.NewButtonWithIcon(t("Nach unten verschieben"), theme.MoveDownIcon(), func() { e.move(1) })
	e.remove = widget.NewButton(t("Entfernen"), e.removeSelected)
	e.save = widget.NewButton(t("Speichern"), func() {
		if err := e.commit(); err != nil {
			dialog.ShowError(err, e.owner.win)
			return
		}
		e.modal.Hide()
	})
	e.save.Importance = widget.HighImportance
	cancel := widget.NewButton(t("Abbrechen"), e.dismiss)
	hints := container.NewVBox(sidebarLabel(t("Nur diese Playlist ändert sich, nicht die Warteschlange."), false), additions, e.count)
	reorder := container.NewGridWithColumns(3, e.up, e.down, e.remove)
	content := container.NewBorder(hints, container.NewVBox(e.notice, reorder), nil, nil, container.NewStack(e.list, e.empty))
	e.modal = dialog.NewCustomWithoutButtons(fmt.Sprintf(t("Titel bearbeiten: %s"), e.name), content, e.owner.win)
	e.modal.SetButtons([]fyne.CanvasObject{cancel, e.save})
	e.modal.SetOnClosed(func() {
		if e.active() {
			e.owner.editor = nil
		}
	})
	e.refresh()
	showPlaylistDialog(e.modal, e.owner.win)
}

func showPlaylistDialog(d *dialog.CustomDialog, w fyne.Window) {
	size := w.Canvas().Size()
	if size.Width > 0 && size.Height > 0 {
		d.Resize(fyne.NewSize(min(size.Width*.90, 680), min(size.Height*.86, 520)))
	}
	d.Show()
}

func (e *playlistEditor) refreshButtons() {
	single := len(e.list.rows) == 1
	sidebarEnable(e.up, single && e.selected > 0 && e.draft.valid(e.selected))
	sidebarEnable(e.down, single && e.draft.valid(e.selected) && e.selected < len(e.draft.tracks)-1)
	sidebarEnable(e.remove, len(e.list.rows) > 0)
	sidebarEnable(e.save, e.draft.dirty())
}

func (e *playlistEditor) refresh() {
	e.list.Refresh()
	e.count.SetText(fmt.Sprintf(e.owner.tr("%d Titel"), len(e.draft.tracks)))
	if len(e.draft.tracks) > 0 {
		e.empty.Hide()
	} else {
		e.empty.Show()
	}
	e.refreshButtons()
}
func (e *playlistEditor) move(delta int) {
	if len(e.list.rows) != 1 || !e.draft.move(e.selected, e.selected+delta) {
		return
	}
	e.revision++
	e.list.Select(e.selected + delta)
	e.refresh()
}
func (e *playlistEditor) removeSelected() { e.removeTracks(e.list.indices()) }

func (e *playlistEditor) removeTracks(indices []int) {
	if !e.draft.removeMany(indices) {
		return
	}
	e.revision++
	e.list.UnselectAll()
	e.refresh()
}
func (e *playlistEditor) add(tracks []string, skipped int) {
	if !e.active() {
		return
	}
	start := len(e.draft.tracks)
	e.draft.tracks = append(e.draft.tracks, tracks...)
	e.revision++
	e.notice.SetText(fmt.Sprintf(e.owner.tr("%d hinzugefügt · %d übersprungen"), len(tracks), skipped))
	e.refresh()
	if len(tracks) > 0 {
		e.list.Select(start)
		e.list.ScrollTo(start)
	}
}
func (e *playlistEditor) commit() error {
	if !e.active() || !e.draft.dirty() {
		return nil
	}
	if err := e.owner.data.Replace(e.name, e.draft.tracks); err != nil {
		return fmt.Errorf("%s: %w", e.owner.tr("Playlist konnte nicht gespeichert werden"), err)
	}
	e.owner.refresh(e.name)
	return nil
}
func (e *playlistEditor) dismiss() {
	if !e.draft.dirty() {
		e.modal.Hide()
		return
	}
	t := e.owner.tr
	d := dialog.NewConfirm(t("Playlist-Änderungen verwerfen?"), t("Die gespeicherte Playlist bleibt unverändert."),
		func(ok bool) {
			if ok {
				e.modal.Hide()
			}
		}, e.owner.win)
	d.SetConfirmText(t("Verwerfen"))
	d.SetDismissText(t("Weiter bearbeiten"))
	d.Show()
}

func (e *playlistEditor) chooseFile() {
	if e.pickerOpen {
		return
	}
	e.pickerOpen = true
	t := e.owner.tr
	d := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
		e.pickerOpen = false
		if !e.active() {
			if file != nil {
				_ = file.Close()
			}
			return
		}
		if err != nil {
			if file != nil {
				_ = file.Close()
			}
			e.owner.queue.showError("Datei konnte nicht geöffnet werden: %w", err)
			return
		}
		if file == nil {
			return
		}
		path, ok := playlistFilePath(file.URI())
		_ = file.Close()
		if !ok {
			e.add(nil, 1)
			return
		}
		pickAudio.remember(e.owner.queue.prefs, filepath.Dir(path))
		e.add([]string{path}, 0)
	}, e.owner.win)
	d.SetTitleText(t("Audiodatei zur Playlist hinzufügen"))
	d.SetConfirmText(t("Hinzufügen"))
	d.SetDismissText(t("Abbrechen"))
	d.SetFilter(storage.NewExtensionFileFilter(extensions(playlist.AudioExtensions)))
	showFileDialog(d, e.owner.win, e.owner.queue.prefs, pickAudio)
}

func playlistFilePath(uri fyne.URI) (string, bool) {
	path, err := localFile(uri)
	if err != nil || !playlist.AudioPath(path) {
		return "", false
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(path)
	return path, err == nil && info.Mode().IsRegular()
}

// acceptDropped consumes drops while the editor owns the window. The caller
// must invoke it before routing files to playback/the shader pack importer.
func (p *playlistsUI) acceptDropped(files []fyne.URI) bool {
	if p.editor == nil {
		return false
	}
	tracks := make([]string, 0, len(files))
	for _, uri := range files {
		if path, ok := playlistFilePath(uri); ok {
			tracks = append(tracks, path)
		}
	}
	p.editor.add(tracks, len(files)-len(tracks))
	return true
}

func (e *playlistEditor) chooseLibrary() {
	if e.pickerOpen || e.owner.librarySearch == nil {
		return
	}
	e.pickerOpen = true
	t, w := e.owner.tr, e.owner.win
	search := widget.NewEntry()
	search.SetPlaceHolder(t("Titel, Künstler oder Album suchen"))
	note := sidebarLabel("", false)
	var tracks []medialib.Track
	selection := -1
	list := widget.NewList(func() int { return len(tracks) }, func() fyne.CanvasObject {
		return sidebarLabel(t("Titel"), false)
	}, func(i widget.ListItemID, obj fyne.CanvasObject) {
		if i < 0 || i >= len(tracks) {
			return
		}
		x := tracks[i]
		parts := []string{x.Title}
		for _, value := range []string{x.Artist, x.Album} {
			if value != "" {
				parts = append(parts, value)
			}
		}
		obj.(*widget.Label).SetText(strings.Join(parts, " · "))
	})
	add := widget.NewButton(t("Zur Playlist hinzufügen"), func() {
		if selection < 0 || selection >= len(tracks) || !e.active() {
			return
		}
		e.add([]string{tracks[selection].Path}, 0)
		note.SetText(t("Zur Playlist hinzugefügt."))
	})
	add.Importance = widget.HighImportance
	list.OnSelected = func(i widget.ListItemID) { selection = i; add.Enable() }
	list.OnUnselected = func(i widget.ListItemID) {
		if selection == i {
			selection = -1
			add.Disable()
		}
	}
	update := func(query string) {
		list.UnselectAll()
		selection = -1
		add.Disable()
		tracks = e.owner.librarySearch(query)
		list.Refresh()
		list.ScrollToTop()
		if len(tracks) == 0 {
			note.SetText(t("Keine passenden Titel."))
		} else {
			note.SetText(fmt.Sprintf(t("%d Titel"), len(tracks)))
		}
	}
	search.OnChanged = update
	search.OnSubmitted = func(string) {
		if len(tracks) == 0 {
			return
		}
		if selection < 0 {
			list.Select(0)
		}
		add.OnTapped()
	}
	body := container.NewBorder(search, note, nil, nil, list)
	d := dialog.NewCustomWithoutButtons(t("Titel aus der Bibliothek"), body, w)
	d.SetButtons([]fyne.CanvasObject{widget.NewButton(t("Schließen"), d.Hide), add})
	d.SetOnClosed(func() { e.pickerOpen = false })
	update("")
	showPlaylistDialog(d, w)
	w.Canvas().Focus(search)
}
