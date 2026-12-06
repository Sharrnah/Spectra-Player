package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"example.local/spectra-player/internal/medialib"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type libraryUI struct {
	win              fyne.Window
	queue            *queueUI
	tr               func(string) string
	location         string
	data             medialib.Catalog
	searchIndex      medialib.SearchIndex
	order            medialib.Order
	filtered         []medialib.Track
	selection        int
	search           *widget.Entry
	clearSearch      *widget.Button
	resultActions    []*widget.Button
	list             *trackList
	message          *widget.Label
	rootsLabel       *widget.Label
	addFolder        *widget.Button
	content          *fyne.Container
	emptyHelp        fyne.CanvasObject
	emptyText        *widget.Label
	loading          bool
	scanning         bool
	scanButton       *widget.Button
	cancelScan       context.CancelFunc
	playlistItems    func([]string) []*fyne.MenuItem
	onCatalogChanged func(medialib.SearchIndex)
}

func newLibrary(win fyne.Window, q *queueUI, base string, tr func(string) string) *libraryUI {
	if base == "" {
		if config, err := os.UserConfigDir(); err == nil {
			base = filepath.Join(config, "Spectra Player")
		}
	}
	location := ""
	if base != "" {
		location = filepath.Join(base, "media-library.json")
	}
	return &libraryUI{win: win, queue: q, tr: tr, selection: -1, location: location, order: medialib.ParseOrder(q.prefs.String("library-order"))}
}

// restoreCached keeps JSON decoding and search index construction off the UI
// thread. Commit a complete snapshot before enabling actions that rescan it.
func (l *libraryUI) restoreCached(ready func()) {
	l.loading = true
	l.setStatus(l.tr("Bibliothek wird geladen …"))
	l.refreshControls()
	location, order := l.location, l.order
	go func() {
		cached, err := readCatalog(location)
		var searchIndex medialib.SearchIndex
		if err == nil {
			searchIndex = medialib.NewSearchIndex(cached.Tracks).Ordered(order)
		}
		select {
		case <-l.queue.closed:
			return
		default:
		}
		fyne.Do(func() {
			select {
			case <-l.queue.closed:
				return
			default:
			}
			l.loading = false
			l.data = cached
			l.setSearchIndex(searchIndex)
			l.filter()
			l.refreshControls()
			switch {
			case err != nil && !errors.Is(err, os.ErrNotExist):
				l.setStatus(l.tr("Gespeicherte Bibliothek konnte nicht gelesen werden."))
			default:
				l.setStatus("")
			}
			ready()
		})
	}()
}

func readCatalog(path string) (medialib.Catalog, error) {
	var cached medialib.Catalog
	info, err := os.Stat(path)
	if err != nil {
		return cached, err
	}
	const maxCatalogSize = 256 << 20
	if !info.Mode().IsRegular() || info.Size() > maxCatalogSize {
		return cached, errors.New("not a supported library index file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cached, err
	}
	if err = json.Unmarshal(b, &cached); err != nil {
		return medialib.Catalog{}, err
	}
	return cached, nil
}

func (l *libraryUI) panel() fyne.CanvasObject {
	t := l.tr
	l.search = widget.NewEntry()
	l.search.SetPlaceHolder(t("Titel, Künstler oder Album suchen"))
	l.clearSearch = widget.NewButtonWithIcon("", theme.CancelIcon(), func() {
		l.search.SetText("")
		l.win.Canvas().Focus(l.search)
	})
	l.clearSearch.Importance = widget.LowImportance
	l.search.ActionItem = l.clearSearch
	l.message = sidebarLabel("", false)
	l.message.Hide()
	l.rootsLabel = sidebarLabel("", false)
	l.emptyText = sidebarLabel("", false)
	l.emptyHelp = sidebarEmpty(l.emptyText)
	l.list = newTrackList(func() int { return len(l.filtered) }, func() fyne.CanvasObject {
		return newLibraryRow(l)
	}, func(i widget.ListItemID, obj fyne.CanvasObject) {
		row := obj.(*libraryRow)
		if i < 0 || i >= len(l.filtered) {
			row.bind(-1, medialib.Track{})
			return
		}
		row.bind(i, l.filtered[i])
	}, func(i int) { l.selection = i }, func() bool {
		c := l.win.Canvas()
		return l.content != nil && l.content.Visible() && c.Focused() == l.list && c.Overlays().Top() == nil
	}, nil)
	l.search.OnChanged = func(string) { l.filter() }
	l.search.OnSubmitted = func(string) { l.playResult() }
	l.addFolder = widget.NewButtonWithIcon(t("Musikordner hinzufügen"), theme.FolderOpenIcon(), l.chooseRoot)
	l.scanButton = widget.NewButton(t("Scan abbrechen"), l.cancelActiveScan)
	options := sidebarMenu(l.win, t("Optionen"), l.optionItems)
	play := widget.NewButton(t("Abspielen"), l.playResult)
	appendSelected := widget.NewButton(t("Zur Warteschlange"), func() {
		tracks := l.selectedTracks()
		if len(tracks) == 0 {
			if track, ok := l.selected(); ok {
				tracks = []medialib.Track{track}
			}
		}
		if len(tracks) > 0 {
			l.add(tracks, false)
		}
	})
	l.resultActions = []*widget.Button{play, appendSelected}
	l.filter()
	l.refreshControls()
	top := container.NewVBox(
		sidebarIntro(t("Musiksammlung"), t("Deine Musikordner durchsuchen."), options),
		l.search,
		l.addFolder,
	)
	bottom := container.NewVBox(l.rootsLabel, l.message, l.scanButton, container.NewGridWithColumns(2, play, appendSelected))
	l.content = container.NewBorder(top, bottom, nil, nil, container.NewStack(l.list, l.emptyHelp))
	return l.content
}

func (l *libraryUI) optionItems() []*fyne.MenuItem {
	t := l.tr
	settingsReady := !l.loading && !l.scanning
	orderMenu := fyne.NewMenu(t("Sortieren nach"))
	orders := []medialib.Order{medialib.OrderPath, medialib.OrderTitle, medialib.OrderArtist, medialib.OrderAlbum}
	labels := []string{t("Dateipfad"), t("Titel"), t("Interpret"), t("Album")}
	for i, order := range orders {
		item := sidebarAction(labels[i], !l.loading, func() {
			l.order = order
			l.queue.prefs.SetString("library-order", string(l.order))
			l.searchIndex = l.searchIndex.Ordered(l.order)
			l.filter()
		})
		item.Checked = l.order == order
		orderMenu.Items = append(orderMenu.Items, item)
	}
	sort := sidebarAction(orderMenu.Label, !l.loading, nil)
	sort.ChildMenu = orderMenu
	items := []*fyne.MenuItem{
		sidebarAction(t("Musikordner hinzufügen"), settingsReady, l.chooseRoot),
		sidebarBool(t("Unterordner einbeziehen"), func() bool {
			return l.queue.prefs.BoolWithFallback("library-recursive", true)
		}, func(v bool) { l.queue.prefs.SetBool("library-recursive", v) }),
		sidebarAction(t("Quellen verwalten"), settingsReady && len(l.data.Roots) > 0, l.showRoots),
		sidebarAction(t("Neu scannen"), settingsReady && len(l.data.Roots) > 0, l.scan),
		fyne.NewMenuItemSeparator(),
		sort,
		sidebarAction(t("Gefundene Titel zur Warteschlange"), len(l.filtered) > 0, func() { l.add(l.filtered, false) }),
	}
	if tracks := l.selectedTracks(); len(tracks) > 0 && l.playlistItems != nil {
		items = append(items, l.playlistMenu(tracks))
	}
	return items
}

func (l *libraryUI) playlistMenu(tracks []medialib.Track) *fyne.MenuItem {
	label := l.tr("Zu Playlist hinzufügen")
	item := fyne.NewMenuItem(label, nil)
	item.ChildMenu = fyne.NewMenu(label, l.playlistItems(libraryTrackPaths(tracks))...)
	return item
}

func (l *libraryUI) trackMenu(track medialib.Track) *fyne.Menu {
	t := l.tr
	tracks := l.selectedTracks()
	if len(tracks) == 0 {
		tracks = []medialib.Track{track}
	}
	items := []*fyne.MenuItem{
		fyne.NewMenuItem(t("Abspielen"), func() { l.add([]medialib.Track{track}, true) }),
		fyne.NewMenuItem(t("Zur Warteschlange"), func() { l.add(tracks, false) }),
	}
	if l.playlistItems != nil {
		items = append(items, fyne.NewMenuItemSeparator(), l.playlistMenu(tracks))
	}
	return fyne.NewMenu(track.Title, items...)
}

func (l *libraryUI) refreshControls() {
	if l.loading || len(l.data.Roots) > 0 {
		l.addFolder.Hide()
	} else {
		l.addFolder.Show()
	}
	sidebarEnable(l.addFolder, !l.scanning)
	if l.scanning {
		l.scanButton.Show()
	} else {
		l.scanButton.Hide()
	}
	sidebarEnable(l.scanButton, l.scanning)
	if l.content != nil {
		l.content.Refresh()
	}
}

func (l *libraryUI) cancelActiveScan() {
	if l.cancelScan == nil {
		return
	}
	l.cancelScan()
	l.scanButton.Disable()
	l.setStatus(l.tr("Scan wird abgebrochen …"))
}

func (l *libraryUI) selected() (medialib.Track, bool) {
	if len(l.filtered) == 0 {
		return medialib.Track{}, false
	}
	index := l.selection
	if index < 0 || index >= len(l.filtered) {
		index = 0
	}
	return l.filtered[index], true
}

func (l *libraryUI) selectedTracks() []medialib.Track {
	indices := l.list.indices()
	tracks := make([]medialib.Track, 0, len(indices))
	for _, i := range indices {
		if i >= 0 && i < len(l.filtered) {
			tracks = append(tracks, l.filtered[i])
		}
	}
	return tracks
}

func (l *libraryUI) playResult() {
	if track, ok := l.selected(); ok {
		l.add([]medialib.Track{track}, true)
	}
}
func (l *libraryUI) filter() {
	l.selection = -1
	l.list.UnselectAll()
	l.filtered = l.searchIndex.Search(l.search.Text)
	for _, action := range l.resultActions {
		if len(l.filtered) > 0 {
			action.Enable()
		} else {
			action.Disable()
		}
	}
	if l.search.Text == "" {
		l.clearSearch.Disable()
	} else {
		l.clearSearch.Enable()
	}
	l.list.Refresh()
	l.list.ScrollToTop()
	l.rootsLabel.SetText(fmt.Sprintf(l.tr("Treffer: %d · Quellen: %d"), len(l.filtered), len(l.data.Roots)))
	if len(l.filtered) > 0 || l.loading || len(l.data.Roots) == 0 {
		l.emptyHelp.Hide()
	} else {
		if l.search.Text != "" {
			l.emptyText.SetText(l.tr("Keine passenden Titel."))
		} else {
			l.emptyText.SetText(l.tr("Keine Titel in der Bibliothek."))
		}
		l.emptyHelp.Show()
	}
}
func (l *libraryUI) setStatus(message string) {
	sidebarSetLabel(l.message, message)
	if l.content != nil {
		l.content.Refresh()
	}
}

func libraryTrackPaths(tracks []medialib.Track) []string {
	paths := make([]string, 0, len(tracks))
	for _, track := range tracks {
		paths = append(paths, track.Path)
	}
	return paths
}

func (l *libraryUI) add(tracks []medialib.Track, play bool) {
	count := l.queue.appendTracks(libraryTrackPaths(tracks), play)
	l.setStatus(fmt.Sprintf(l.tr("%d Titel zur Warteschlange hinzugefügt."), count))
}

func (l *libraryUI) chooseRoot() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, l.win)
			return
		}
		if uri == nil {
			return
		}
		p, err := localFile(uri)
		if err != nil {
			dialog.ShowError(err, l.win)
			return
		}
		pickMusicFolder.remember(l.queue.prefs, p)
		l.addRoot(p, l.queue.prefs.BoolWithFallback("library-recursive", true))
	}, l.win)
	d.SetTitleText(l.tr("Musikordner hinzufügen"))
	d.SetConfirmText(l.tr("Hinzufügen"))
	d.SetDismissText(l.tr("Abbrechen"))
	showFileDialog(d, l.win, l.queue.prefs, pickMusicFolder)
}
func (l *libraryUI) addRoot(path string, recursive bool) {
	if l.scanning {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		dialog.ShowError(err, l.win)
		return
	}
	for i, root := range l.data.Roots {
		if root.Path == abs {
			l.data.Roots[i].Recursive = recursive
			l.scan()
			return
		}
	}
	l.data.Roots = append(l.data.Roots, medialib.Root{Path: abs, Recursive: recursive})
	l.store()
	l.scan()
}
func (l *libraryUI) showRoots() {
	if l.scanning {
		return
	}
	i := -1
	roots := widget.NewList(func() int { return len(l.data.Roots) }, func() fyne.CanvasObject {
		a := widget.NewLabel("")
		a.Truncation = fyne.TextTruncateEllipsis
		return a
	}, func(index widget.ListItemID, obj fyne.CanvasObject) {
		if index >= 0 && index < len(l.data.Roots) {
			root := l.data.Roots[index]
			str := root.Path
			if root.Recursive {
				str += " · " + l.tr("mit Unterordnern")
			}
			obj.(*widget.Label).SetText(str)
		}
	})
	roots.OnSelected = func(index widget.ListItemID) { i = index }
	var popup *widget.PopUp
	remove := widget.NewButton(l.tr("Quelle entfernen"), func() {
		if i < 0 || i >= len(l.data.Roots) || l.scanning {
			return
		}
		l.data.Roots = append(l.data.Roots[:i], l.data.Roots[i+1:]...)
		l.store()
		popup.Hide()
		l.scan()
	})
	popup = newUtilityPopup(l.win, l.tr("Quellen"), l.tr("Schließen"), container.NewGridWrap(fyne.NewSize(530, 250), container.NewBorder(nil, remove, nil, nil, roots)))
	popup.Show()
}

func (l *libraryUI) scan() {
	if l.scanning {
		return
	}
	l.scanning = true
	ctx, cancel := context.WithCancel(context.Background())
	l.cancelScan = cancel
	l.refreshControls()
	l.setStatus(l.tr("Musikbibliothek wird gescannt …"))
	roots := append([]medialib.Root(nil), l.data.Roots...)
	previous := l.data.Tracks // Replaced on the UI goroutine, never modified in place.
	go func() {
		go func() {
			select {
			case <-l.queue.closed:
				cancel()
			case <-ctx.Done():
			}
		}()
		tracks, skipped, err := medialib.RefreshContext(ctx, roots, previous)
		var searchIndex medialib.SearchIndex
		if ctx.Err() == nil {
			searchIndex = medialib.NewSearchIndex(tracks)
		}
		select {
		case <-l.queue.closed:
			return
		default:
		}
		fyne.Do(func() {
			select {
			case <-l.queue.closed:
				return
			default:
			}
			l.scanning = false
			l.cancelScan = nil
			l.refreshControls()
			defer cancel()
			if ctx.Err() != nil {
				l.setStatus(l.tr("Scan abgebrochen. Die Bibliothek bleibt unverändert."))
				return
			}
			l.data.Tracks = tracks
			l.setSearchIndex(searchIndex.Ordered(l.order))
			l.filter()
			if err != nil {
				l.setStatus(l.tr("Nicht alle Musikordner erreichbar. Vorhandene Einträge bleiben erhalten."))
			} else {
				l.setStatus(fmt.Sprintf(l.tr("%d Titel · %d übersprungen"), len(tracks), skipped))
			}
			l.store()
		})
	}()
}

func (l *libraryUI) setSearchIndex(index medialib.SearchIndex) {
	l.searchIndex = index
	if l.onCatalogChanged != nil {
		l.onCatalogChanged(index)
	}
}

func (l *libraryUI) store() {
	if l.location == "" {
		l.setStatus(l.tr("Bibliothek konnte nicht gespeichert werden."))
		return
	}
	if err := saveJSON(l.location, l.data); err != nil {
		l.setStatus(l.tr("Bibliothek konnte nicht gespeichert werden."))
	}
}

// A replaced index should never leave a partial JSON file on disk.
func saveJSON(path string, data any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "index-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = json.NewEncoder(tmp).Encode(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
