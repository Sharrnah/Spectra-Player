package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/playlist"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

const queueKey = "playlist-v1"
const recursiveKey = "include-subfolders"

var errLocalFile = errors.New("Nur lokale Dateien und Ordner werden unterstützt.")

type queueUI struct {
	window     fyne.Window
	prefs      fyne.Preferences
	data       playlist.Queue
	engine     *player.Engine
	load       func(string) error
	selected   int
	revision   uint64
	ended      bool
	advanceRun *queueAdvance
	list       *trackList
	marker     queueMarker
	status     *widget.Label
	count      *widget.Label
	emptyHelp  fyne.CanvasObject
	content    *fyne.Container
	shuffle    *widget.Check
	repeat     *widget.Select
	closed     <-chan struct{}
	locale     i18n.Localizer
	labels     *trackLabels
	errors     *errorDialogs
}

func newQueue(window fyne.Window, prefs fyne.Preferences, engine *player.Engine, load func(string) error, closed <-chan struct{}, locale i18n.Localizer, dialogs *errorDialogs) *queueUI {
	q := &queueUI{window: window, prefs: prefs, engine: engine, load: load, selected: -1, data: playlist.New(), closed: closed, locale: locale, errors: dialogs}
	if raw := prefs.String(queueKey); raw != "" {
		var restored playlist.Queue
		if json.Unmarshal([]byte(raw), &restored) == nil {
			restored.Validate()
			q.data = restored
		}
	}
	q.initPlaybackModes()
	return q
}

func (q *queueUI) trackLabel(path string) string {
	if q.labels == nil {
		return trackLabel(path, medialib.Track{})
	}
	return q.labels.label(path)
}

func (q *queueUI) initPlaybackModes() {
	t := q.locale.T
	q.shuffle = widget.NewCheck(t("Zufall"), nil)
	q.shuffle.SetChecked(q.data.Shuffle)
	q.shuffle.OnChanged = func(v bool) {
		q.queueEdited()
		q.data.SetShuffle(v)
		q.save()
	}
	repeatModes := []playlist.Repeat{playlist.None, playlist.All, playlist.One}
	repeatLabels := []string{t("Aus"), t("Alle"), t("Ein Titel")}
	q.repeat = widget.NewSelect(repeatLabels, nil)
	for i, mode := range repeatModes {
		if q.data.Repeat == mode {
			q.repeat.SetSelectedIndex(i)
			break
		}
	}
	q.repeat.OnChanged = func(label string) {
		for i, option := range repeatLabels {
			if label == option {
				q.queueEdited()
				q.data.Repeat = repeatModes[i]
				q.save()
				break
			}
		}
	}
}

func (q *queueUI) panel() fyne.CanvasObject {
	t := q.locale.T
	q.status = sidebarLabel("", false)
	q.status.Hide()
	q.count = sidebarLabel("", false)
	q.emptyHelp = sidebarEmpty(sidebarLabel(t("Dateien hierher ziehen oder hinzufügen."), false))
	q.list = newTrackList(func() int { return len(q.data.Tracks) }, func() fyne.CanvasObject {
		return newQueueRow(q)
	}, func(i int, obj fyne.CanvasObject) {
		if i >= 0 && i < len(q.data.Tracks) {
			obj.(*queueRow).bind(i)
		}
	}, func(i int) { q.selected = i }, func() bool {
		c := q.window.Canvas()
		return c.Focused() == q.list && c.Overlays().Top() == nil && q.content.Visible()
	}, func() { q.remove(q.list.indices()...) })
	add := sidebarMenu(q.window, t("Hinzufügen"), q.addMenuItems)
	more := sidebarMenu(q.window, t("Mehr"), q.queueMenuItems)
	q.refresh()
	top := container.NewVBox(
		container.NewBorder(nil, nil, nil, add, sidebarLabel(t("Aktuelle Wiedergabe"), true)),
		container.NewBorder(nil, nil, nil, more, q.count),
	)
	q.content = container.NewBorder(top, q.status, nil, nil, container.NewStack(q.list, q.emptyHelp))
	return q.content
}

func (q *queueUI) addMenuItems() []*fyne.MenuItem {
	t := q.locale.T
	return []*fyne.MenuItem{
		fyne.NewMenuItem(t("Datei öffnen"), q.chooseTrack),
		fyne.NewMenuItem(t("Ordner öffnen"), q.chooseFolder),
		fyne.NewMenuItem(t("M3U laden"), q.choosePlaylist),
		fyne.NewMenuItemSeparator(),
		sidebarBool(t("Unterordner einbeziehen"), func() bool { return q.prefs.Bool(recursiveKey) }, func(v bool) {
			q.prefs.SetBool(recursiveKey, v)
		}),
	}
}

// More and the row's context menu use the same commands. Keep the exact
// occurrence scoped to the queue revision so a stale popup cannot act on a
// different row (including another occurrence of the same file).
func (q *queueUI) rowMenuItems(index int) []*fyne.MenuItem {
	t := q.locale.T
	count, revision := len(q.data.Tracks), q.revision
	hasRow := index >= 0 && index < count
	forRow := func(label string, enabled bool, action func()) *fyne.MenuItem {
		enabled = hasRow && enabled
		return sidebarAction(t(label), enabled, func() {
			if enabled && q.revision == revision {
				action()
			}
		})
	}
	indices := []int{index}
	if q.list.isSelected(index) {
		indices = q.list.indices()
	}
	single := len(indices) == 1
	return []*fyne.MenuItem{
		forRow("Abspielen", true, func() { q.play(index) }),
		forRow("Nach oben verschieben", single && index > 0, func() { q.move(index, index-1) }),
		forRow("Nach unten verschieben", single && index < count-1, func() { q.move(index, index+1) }),
		forRow("Entfernen", true, func() { q.remove(indices...) }),
	}
}

func (q *queueUI) queueMenuItems() []*fyne.MenuItem {
	t := q.locale.T
	hasTracks := len(q.data.Tracks) > 0
	return append(q.rowMenuItems(q.selected),
		fyne.NewMenuItemSeparator(),
		sidebarAction(t("M3U speichern"), hasTracks, q.export),
		sidebarAction(t("Warteschlange leeren"), hasTracks, q.clear),
	)
}

func (q *queueUI) remove(indices ...int) {
	current := q.data.Current
	if !q.data.RemoveMany(indices) {
		return
	}
	if current >= 0 && q.data.Current < 0 {
		q.engine.Close()
	}
	q.list.UnselectAll()
	q.sync()
}

func (q *queueUI) clear() {
	if len(q.data.Tracks) == 0 {
		return
	}
	t := q.locale.T
	dialog.ShowCustomConfirm(t("Warteschlange leeren"), t("Leeren"), t("Abbrechen"), widget.NewLabel(t("Es werden keine Musikdateien gelöscht.")), func(ok bool) {
		if !ok {
			return
		}
		q.engine.Close()
		q.data.Tracks = nil
		q.data.Current = -1
		q.data.SetShuffle(q.data.Shuffle)
		q.selected = -1
		q.list.UnselectAll()
		q.sync()
	}, q.window)
}

func (q *queueUI) setStatus(message string) {
	sidebarSetLabel(q.status, message)
	if q.content != nil {
		q.content.Refresh()
	}
}

func (q *queueUI) refresh() {
	q.marker = playbackMarker(q.engine.Snapshot())
	if q.count != nil {
		count := len(q.data.Tracks)
		switch {
		case count == 1 && q.locale.Language == i18n.English:
			q.count.SetText("1 track")
		default:
			q.count.SetText(fmt.Sprintf(q.locale.T("%d Titel"), count))
		}
	}
	if q.list != nil {
		q.list.Refresh()
	}
	if q.emptyHelp != nil {
		if len(q.data.Tracks) == 0 {
			q.emptyHelp.Show()
		} else {
			q.emptyHelp.Hide()
		}
	}
}
func (q *queueUI) sync() {
	q.queueEdited()
	q.revision++
	q.refresh()
	q.save()
}

// Queued indices become stale after an edit. If autoplay was interrupted,
// let the next tick calculate a fresh order for the still-finished track.
func (q *queueUI) queueEdited() {
	if q.advanceRun != nil && q.advanceRun.mode == queueAutomatic {
		q.ended = false
	}
	q.cancelAdvance()
}

func (q *queueUI) cancelAdvance() { q.advanceRun = nil }
func (q *queueUI) save() {
	if data, err := json.Marshal(q.data); err == nil {
		q.prefs.SetString(queueKey, string(data))
	}
}

// startPlaylist only replaces the queue after the exact selected track loads.
func (q *queueUI) startPlaylist(tracks []string, index int) error {
	q.cancelAdvance()
	if err := q.load(tracks[index]); err != nil {
		return err
	}
	q.data.Tracks = slices.Clone(tracks)
	q.data.Current = -1
	q.data.SetShuffle(q.data.Shuffle)
	q.data.Activate(index, false)
	q.ended = false
	q.list.UnselectAll()
	q.sync()
	q.list.Select(index)
	q.list.ScrollTo(index)
	return nil
}

func (q *queueUI) loadTrack(index int, back bool) error {
	if err := q.load(q.data.Tracks[index]); err != nil {
		return err
	}
	q.cancelAdvance()
	q.ended = false
	q.data.Activate(index, back)
	if len(q.list.rows) <= 1 {
		q.list.Select(index)
	}
	q.sync()
	return nil
}

func (q *queueUI) play(index int) bool {
	if index < 0 || index >= len(q.data.Tracks) {
		return false
	}
	q.cancelAdvance()
	if err := q.loadTrack(index, false); err != nil {
		q.setStatus(q.locale.T("Datei nicht abspielbar"))
		q.showError("Datei nicht abspielbar: %w", err)
		return false
	}
	q.list.ScrollTo(index)
	return true
}

// A scan owns a finite, duplicate-free candidate order. Its identity keeps
// deferred batches from overriding later transport commands or queue edits.
type queueScanMode uint8

const (
	queueNext queueScanMode = iota
	queueAutomatic
	queueStart
	queuePrevious
	queueDropped
)

type queueAdvance struct {
	mode       queueScanMode
	candidates []int
	attempted  int
	firstError error
}

// All candidates would fail if no output device could be initialized.
type audioOutputError struct{ error }

func (e audioOutputError) Unwrap() error { return e.error }

// Advancing past missing or damaged items must never pop up a blocking dialog.
func (q *queueUI) advance(mode queueScanMode) {
	q.beginAdvance(mode, q.postAdvance)
}

func (q *queueUI) postAdvance(next func()) {
	time.AfterFunc(16*time.Millisecond, func() {
		select {
		case <-q.closed:
			return
		default:
			fyne.Do(next)
		}
	})
}

// schedule posts a continuation back to the UI thread after yielding to input.
func (q *queueUI) beginAdvance(mode queueScanMode, schedule func(func())) {
	var candidates []int
	if mode == queuePrevious {
		candidates = q.data.PreviousCandidates()
	} else {
		candidates = q.data.Candidates(mode == queueAutomatic)
	}
	if current := q.data.Current; mode == queueStart && current >= 0 && current < len(q.data.Tracks) {
		// Prefer the restored track, including its bookmark, over shuffle
		// or wraparound. Only try that occurrence once.
		candidates = slices.DeleteFunc(candidates, func(index int) bool { return index == current })
		candidates = append([]int{current}, candidates...)
	}
	if mode == queueStart && len(candidates) == 0 {
		return
	}
	q.startAdvance(mode, candidates, schedule)
}

func (q *queueUI) startAdvance(mode queueScanMode, candidates []int, schedule func(func())) {
	run := &queueAdvance{mode: mode, candidates: candidates}
	q.advanceRun = run
	q.advanceBatch(run, schedule)
}

func (q *queueUI) advanceBatch(run *queueAdvance, schedule func(func())) {
	if q.advanceRun != run {
		return
	}
	select {
	case <-q.closed:
		q.cancelAdvance()
		return
	default:
	}
	const batchSize = 8
	end := min(run.attempted+batchSize, len(run.candidates))
	for run.attempted < end {
		index := run.candidates[run.attempted]
		err := q.loadTrack(index, run.mode == queuePrevious)
		if err == nil {
			message := ""
			switch {
			case run.attempted == 1:
				message = q.locale.T("1 nicht abspielbaren Titel übersprungen")
			case run.attempted > 1:
				message = fmt.Sprintf(q.locale.T("%d nicht abspielbare Titel übersprungen"), run.attempted)
			}
			// The status changes the viewport height. Scroll after laying it out.
			q.setStatus(message)
			q.list.ScrollTo(index)
			return
		}
		var outputErr audioOutputError
		if errors.As(err, &outputErr) {
			q.cancelAdvance()
			q.setStatus(q.locale.T("Audioausgabe konnte nicht gestartet werden"))
			if run.mode == queueStart || run.mode == queueDropped {
				q.showError("%w", err)
			}
			return
		}
		if run.firstError == nil {
			run.firstError = err
		}
		run.attempted++
	}
	if run.attempted < len(run.candidates) {
		schedule(func() { q.advanceBatch(run, schedule) })
		return
	}
	q.cancelAdvance()
	switch {
	case run.mode == queueStart:
		q.setStatus(q.locale.T("Kein Titel in der Warteschlange abspielbar."))
		q.showError("Kein Titel in der Warteschlange abspielbar. Erste Fehlermeldung: %w", run.firstError)
	case run.mode == queueDropped:
		q.setStatus(q.locale.T("Datei nicht abspielbar"))
		q.showError("Datei nicht abspielbar: %w", run.firstError)
	case run.mode == queuePrevious && run.attempted > 0:
		q.setStatus(q.locale.T("Kein abspielbarer vorheriger Titel gefunden."))
	case run.mode == queuePrevious:
		q.setStatus(q.locale.T("Kein vorheriger Titel."))
	case run.attempted > 0:
		q.setStatus(q.locale.T("Kein erreichbarer Folgetitel gefunden."))
	default:
		q.setStatus(q.locale.T("Ende der Warteschlange"))
	}
}

func (q *queueUI) toggle() {
	q.cancelAdvance()
	state := q.engine.Snapshot()
	if state.Path == "" {
		if q.selected >= 0 {
			q.play(q.selected)
		} else {
			q.advance(queueStart)
		}
		return
	}
	if err := q.engine.Toggle(); err != nil {
		q.showError("Wiedergabe konnte nicht geändert werden: %w", err)
	}
}
func (q *queueUI) previous() {
	q.cancelAdvance()
	s := q.engine.Snapshot()
	if s.Position > 3 {
		if err := q.engine.Seek(0); err != nil {
			q.showError("Wiedergabeposition konnte nicht geändert werden: %w", err)
		}
		return
	}
	q.advance(queuePrevious)
}
func (q *queueUI) next() { q.advance(queueNext) }

func (q *queueUI) tick(s player.Snapshot) {
	if marker := playbackMarker(s); marker != q.marker {
		q.marker = marker
		if q.list != nil && q.data.Current >= 0 {
			q.list.RefreshItem(q.data.Current)
		}
	}
	if !s.Finished {
		q.ended = false
		return
	}
	if q.ended {
		return
	}
	q.ended = true
	if q.advanceRun == nil {
		q.advance(queueAutomatic)
	}
}

func localFile(uri fyne.URI) (string, error) {
	if uri == nil || uri.Scheme() != "file" {
		return "", errLocalFile
	}
	return filepath.FromSlash(uri.Path()), nil
}
func extensions(names []string) []string {
	out := append([]string(nil), names...)
	for _, name := range names {
		out = append(out, strings.ToUpper(name))
	}
	return out
}

func (q *queueUI) showError(message string, err error) {
	text := fmt.Errorf(q.locale.T(message), err).Error()
	if errors.Is(err, errLocalFile) {
		text = q.locale.T(errLocalFile.Error())
	} else if errors.Is(err, videomedia.ErrTools) {
		text = q.locale.T("Video-Werkzeuge fehlen. Entpacke die gesamte Spectra-Player-ZIP inklusive des Ordners video-tools.")
	}
	q.errors.show(text)
}

func (q *queueUI) labelFileDialog(d *dialog.FileDialog, title, action string) {
	d.SetTitleText(q.locale.T(title))
	d.SetConfirmText(q.locale.T(action))
	d.SetDismissText(q.locale.T("Abbrechen"))
}

func (q *queueUI) chooseTrack() {
	d := dialog.NewFileOpen(func(f fyne.URIReadCloser, err error) {
		if err != nil {
			q.showError("Datei konnte nicht geöffnet werden: %w", err)
			return
		}
		if f == nil {
			return
		}
		uri := f.URI()
		_ = f.Close()
		if path, err := localFile(uri); err != nil {
			q.showError("Datei konnte nicht geöffnet werden: %w", err)
		} else {
			pickAudio.remember(q.prefs, filepath.Dir(path))
			q.addInput([]string{path}, queueImportIfIdle)
		}
	}, q.window)
	q.labelFileDialog(d, "Datei öffnen", "Öffnen")
	d.SetFilter(storage.NewExtensionFileFilter(extensions(playlist.MediaExtensions)))
	showFileDialog(d, q.window, q.prefs, pickAudio)
}
func (q *queueUI) chooseFolder() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			q.showError("Ordner konnte nicht geöffnet werden: %w", err)
			return
		}
		if uri == nil {
			return
		}
		if path, err := localFile(uri); err != nil {
			q.showError("Ordner konnte nicht geöffnet werden: %w", err)
		} else {
			pickMusicFolder.remember(q.prefs, path)
			q.addInput([]string{path}, queueImportIfIdle)
		}
	}, q.window)
	q.labelFileDialog(d, "Ordner öffnen", "Öffnen")
	showFileDialog(d, q.window, q.prefs, pickMusicFolder)
}
func (q *queueUI) choosePlaylist() {
	d := dialog.NewFileOpen(func(f fyne.URIReadCloser, err error) {
		if err != nil {
			q.showError("Wiedergabeliste konnte nicht geöffnet werden: %w", err)
			return
		}
		if f == nil {
			return
		}
		uri := f.URI()
		_ = f.Close()
		if path, err := localFile(uri); err != nil {
			q.showError("Wiedergabeliste konnte nicht geöffnet werden: %w", err)
		} else {
			pickM3UImport.remember(q.prefs, filepath.Dir(path))
			q.addInput([]string{path}, queueImportIfIdle)
		}
	}, q.window)
	q.labelFileDialog(d, "M3U laden", "Öffnen")
	d.SetFilter(storage.NewExtensionFileFilter(extensions([]string{".m3u", ".m3u8"})))
	showFileDialog(d, q.window, q.prefs, pickM3UImport)
}

func (q *queueUI) export() {
	if len(q.data.Tracks) == 0 {
		q.setStatus(q.locale.T("Noch keine Titel zum Speichern."))
		return
	}
	tracks := append([]string(nil), q.data.Tracks...)
	d := dialog.NewFileSave(func(dst fyne.URIWriteCloser, err error) {
		if err != nil {
			q.showError("Wiedergabeliste konnte nicht gespeichert werden: %w", err)
			return
		}
		if dst == nil {
			return
		}
		path, err := localFile(dst.URI())
		if err == nil {
			err = playlist.WriteM3U(dst, filepath.Dir(path), tracks)
		}
		closeErr := dst.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			q.showError("Wiedergabeliste konnte nicht gespeichert werden: %w", err)
			return
		}
		pickM3UExport.remember(q.prefs, filepath.Dir(path))
		q.setStatus(fmt.Sprintf(q.locale.T("Gespeichert: %s"), filepath.Base(path)))
	}, q.window)
	q.labelFileDialog(d, "M3U speichern", "Speichern")
	d.SetFileName(q.locale.T("Wiedergabeliste.m3u8"))
	d.SetFilter(storage.NewExtensionFileFilter(extensions([]string{".m3u", ".m3u8"})))
	showFileDialog(d, q.window, q.prefs, pickM3UExport)
}

type queueInputPolicy uint8

const (
	queueImportIfIdle queueInputPolicy = iota
	queueImportFromDrop
)

type queueInput struct {
	paths, direct []string
	skipped       int
	firstError    error
}

func scanQueueInput(inputs []string, recursive bool) (result queueInput) {
	for _, p := range inputs {
		p, err := filepath.Abs(p)
		var info os.FileInfo
		if err == nil {
			info, err = os.Stat(p)
		}
		if err == nil {
			switch {
			case info.IsDir():
				list, n, e := playlist.Folder(p, recursive)
				result.paths = append(result.paths, list...)
				result.skipped += n
				err = e
			case playlist.IsPlaylist(p):
				f, e := os.Open(p)
				if e == nil {
					list, n, e := playlist.ReadM3U(f, filepath.Dir(p))
					result.paths = append(result.paths, list...)
					result.skipped += n
					_ = f.Close()
					err = e
				} else {
					err = e
				}
			case playlist.MediaPath(p) && info.Mode().IsRegular():
				result.paths = append(result.paths, p)
				result.direct = append(result.direct, p)
			default:
				result.skipped++
			}
		}
		if err != nil {
			result.skipped++
			if result.firstError == nil {
				result.firstError = err
			}
		}
	}
	return
}

// Bulk scanning runs off the GUI thread. All queue mutations happen on it.
func (q *queueUI) addInput(inputs []string, policy queueInputPolicy) {
	recursive := q.prefs.Bool(recursiveKey)
	q.setStatus(q.locale.T("Prüfe Dateien …"))
	go func() {
		result := scanQueueInput(inputs, recursive)
		select {
		case <-q.closed:
			return
		default:
		}
		fyne.Do(func() { q.applyInput(result, policy) })
	}()
}

func (q *queueUI) applyInput(result queueInput, policy queueInputPolicy) {
	select {
	case <-q.closed:
		return
	default:
	}

	var directStart, directCount int
	if policy == queueImportFromDrop {
		directStart, directCount = q.data.InsertAfterCurrent(result.direct)
		if directCount > 0 {
			q.list.UnselectAll()
		}
	}
	importStart := len(q.data.Tracks)
	importCount := q.data.Append(result.paths)
	q.sync()
	n := directCount + importCount
	q.setStatus(fmt.Sprintf(q.locale.T("%d hinzugefügt · %d übersprungen"), n, result.skipped))
	if firstErr := result.firstError; firstErr != nil && n == 0 {
		q.showError("Dateien konnten nicht hinzugefügt werden: %w", firstErr)
		return
	}
	if directCount > 0 {
		candidates := make([]int, directCount)
		for i := range candidates {
			candidates[i] = directStart + i
		}
		q.startAdvance(queueDropped, candidates, q.postAdvance)
		return
	}
	if q.engine.Snapshot().Title == "" && len(q.data.Tracks) > 0 {
		index := q.data.Current
		if importCount > 0 {
			index = importStart
		}
		if index < 0 {
			index = q.data.Next(false)
		}
		q.play(index)
	}
}

// appendTracks adds known local music directly from the library or a saved list.
func (q *queueUI) appendTracks(paths []string, play bool) int {
	added := q.data.Append(paths)
	q.sync()
	if play && len(paths) > 0 {
		for i, path := range q.data.Tracks {
			if path == paths[0] || runtime.GOOS == "windows" && strings.EqualFold(path, paths[0]) {
				q.play(i)
				break
			}
		}
	}
	return added
}
