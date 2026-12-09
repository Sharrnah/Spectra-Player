package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"example.local/spectra-player/internal/nativevisual"
	"example.local/spectra-player/internal/spectrapack"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type effectsUI struct {
	window     fyne.Window
	translate  func(string) string
	prefs      fyne.Preferences
	renderer   *nativevisual.Renderer
	closed     <-chan struct{}
	packName   string
	names      []string
	imported   map[string]spectrapack.Effect
	selected   string
	loading    bool
	onSelect   func()
	onStatus   func(string)
	pack       uint64
	sequence   uint64
	loads      uint64
	ready      bool
	levels     bool
	rotation   effectRotation
	rejected   map[string]bool
	automatic  bool
	errors     *errorDialogs
	catalog    packCatalog
	activePath string
	pending    packLoad
	backlog    []packLoad
	crossFade  bool

	extraWindow func() fyne.Window
}

func newEffects(window fyne.Window, prefs fyne.Preferences, translate func(string) string, closed <-chan struct{}, dialogs *errorDialogs) *effectsUI {
	return &effectsUI{window: window, prefs: prefs, translate: translate, closed: closed, rejected: make(map[string]bool), errors: dialogs, catalog: readPackCatalog(prefs)}
}

func (e *effectsUI) selectionLabel() string {
	if e.levels {
		return e.translate("Audiopegel")
	}
	if e.packName == "" {
		return e.translate("Kein Pack geladen")
	}
	return joinContext(e.packName, e.selected)
}

func (e *effectsUI) canChooseEffect() bool {
	return !e.loading && !e.levels && len(e.names) > 0
}

func (e *effectsUI) selectEffect(name string) { e.applyEffect(name, false) }

func (e *effectsUI) applyEffect(name string, automatic bool) {
	shader, ok := e.imported[name]
	if !ok {
		return
	}
	e.rotation.reset()
	e.automatic = automatic
	if e.onSelect != nil {
		e.onSelect()
	}
	e.selected = name
	if i := e.catalog.index(e.activePath); i >= 0 {
		p := &e.catalog.Packs[i]
		p.cursor = name
		if !automatic {
			p.Effect = name
			e.persistCatalog()
		}
	}
	if !automatic {
		e.prefs.SetString("pack-effect", name)
	}
	if e.renderer != nil {
		if e.crossFade {
			e.renderer.SetShaderWithPackTransition(e.pack, name, shader.Source, shader.SimulationPNG)
		} else {
			e.renderer.SetShader(e.pack, name, shader.Source, shader.SimulationPNG)
		}
	}
	e.crossFade = false
}

func (e *effectsUI) rejectEffect(pack uint64, requested, active string) bool {
	if e.pack != pack || e.selected != requested {
		return false
	}
	e.rejected[requested] = true
	e.selected = active
	if active != "" {
		if i := e.catalog.index(e.activePath); i >= 0 {
			p := &e.catalog.Packs[i]
			p.cursor = active
			if !e.automatic {
				p.Effect = active
				e.persistCatalog()
			}
		}
		if !e.automatic {
			e.prefs.SetString("pack-effect", active)
		}
		return true
	}

	// No compiled effect in this pack yet. Try another from this pack, but
	// never reuse a shader or the neutral bars from a different scope.
	if next := nextEffect(e.names, "", e.rejected); next != "" {
		e.applyEffect(next, e.automatic)
	} else {
		e.prefs.SetString("pack-effect", "")
		e.showStatus("Kein Effekt dieses Packs konnte angezeigt werden.")
		if i := e.catalog.index(e.activePath); i >= 0 {
			e.catalog.Packs[i].unavailable = true
		}
		if e.automatic {
			if path := e.catalog.nextSelectedPack(e.activePath); path != "" {
				e.enqueuePacks(packLoad{path: path, automatic: true})
			} else if path := e.recoveryPack(e.activePath); path != "" {
				e.enqueuePacks(packLoad{path: path})
			}
		}
	}
	return true
}

func (e *effectsUI) showStatus(key string) {
	if e.renderer != nil && e.onStatus != nil {
		e.onStatus(e.translate(key))
	}
}

func (e *effectsUI) acceptFrame(pack uint64) bool {
	if pack != e.pack || (pack == 0 && !e.levels) {
		return false
	}
	e.ready = true
	return true
}

func (e *effectsUI) tickRotation(now time.Time, playing bool) {
	popupOpen := e.window != nil && e.window.Canvas().Overlays().Top() != nil
	if !popupOpen && e.extraWindow != nil {
		if window := e.extraWindow(); window != nil {
			popupOpen = window.Canvas().Overlays().Top() != nil
		}
	}
	if !e.rotation.due(now, playing && !popupOpen && !e.loading && e.ready && e.pack != 0 && e.renderer != nil) {
		return
	}
	if path := e.catalog.nextSelectedPack(e.activePath); path != "" {
		e.enqueuePacks(packLoad{path: path, automatic: true})
		return
	}
	if e.catalog.Mix {
		i := e.catalog.index(e.activePath)
		if i >= 0 && (e.catalog.Packs[i].Exclude || e.catalog.Packs[i].unavailable) {
			return
		}
	}
	if next := nextEffect(e.names, e.selected, e.rejected); next != "" {
		e.applyEffect(next, true)
	}
}

const (
	effectIntervalPreference = "visuals-effect-interval"
	defaultEffectInterval    = 30 // seconds of playback
)

func (e *effectsUI) rotationMenu() *fyne.MenuItem {
	type interval struct {
		label   string
		seconds int
	}
	options := []interval{{"Aus", 0}, {"Alle 15 Sekunden", 15}, {"Alle 30 Sekunden", 30}, {"Alle 60 Sekunden", 60}}
	label := e.translate("Automatischer Effektwechsel")
	parent := fyne.NewMenuItem(label, nil)
	items := make([]*fyne.MenuItem, len(options))
	selected := e.prefs.IntWithFallback(effectIntervalPreference, defaultEffectInterval)
	e.rotation.delay = time.Duration(selected) * time.Second
	for i, option := range options {
		item := fyne.NewMenuItem(e.translate(option.label), func() {
			e.rotation.delay = time.Duration(option.seconds) * time.Second
			e.rotation.reset()
			e.prefs.SetInt(effectIntervalPreference, option.seconds)
			for j, other := range items {
				other.Checked = j == i
			}
			e.window.MainMenu().Refresh()
		})
		item.Checked = option.seconds == selected
		items[i] = item
	}
	parent.ChildMenu = fyne.NewMenu(label, items...)
	return parent
}

func (e *effectsUI) chooseEffect() { e.chooseEffectIn(e.window) }

func (e *effectsUI) chooseEffectIn(window fyne.Window) {
	if !e.canChooseEffect() {
		return
	}
	names := slices.Clone(e.names)
	scope := e.pack
	visible := slices.Clone(names)
	search := newDismissibleEntry()
	search.SetPlaceHolder(e.translate("Effekte suchen"))
	list := widget.NewList(func() int { return len(visible) }, func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}, func(i widget.ListItemID, obj fyne.CanvasObject) {
		if i >= 0 && i < len(visible) {
			obj.(*widget.Label).SetText(visible[i])
		}
	})
	empty := widget.NewLabel(e.translate("Keine passenden Effekte."))
	empty.Alignment = fyne.TextAlignCenter
	empty.Hide()
	content := container.NewGridWrap(fyne.NewSize(430, 340), container.NewBorder(search, nil, nil, nil, container.NewStack(list, container.NewCenter(empty))))
	popup := newUtilityPopup(window, e.translate("Effekte"), e.translate("Schließen"), content)
	search.dismiss = popup.Hide
	search.OnChanged = func(value string) {
		list.UnselectAll()
		query := strings.ToLower(strings.TrimSpace(value))
		visible = visible[:0]
		for _, name := range names {
			if strings.Contains(strings.ToLower(name), query) {
				visible = append(visible, name)
			}
		}
		if len(visible) == 0 {
			empty.Show()
		} else {
			empty.Hide()
		}
		list.Refresh()
		list.ScrollToTop()
	}
	selectAt := func(i int) {
		if i >= 0 && i < len(visible) {
			popup.Hide()
			if e.pack == scope {
				e.selectEffect(visible[i])
			}
		}
	}
	list.OnSelected = selectAt
	search.OnSubmitted = func(string) { selectAt(0) }
	popup.Show()
	for i, name := range visible {
		if name == e.selected {
			list.ScrollTo(i)
			break
		}
	}
	window.Canvas().Focus(search)
}

func (e *effectsUI) choosePack() { e.choosePackIn(e.window) }

func (e *effectsUI) choosePackIn(window fyne.Window) {
	if e.loading {
		return
	}
	var popup *widget.PopUp
	archive := widget.NewButtonWithIcon(e.translate("Datei öffnen")+" (ZIP)", theme.FileIcon(), func() {
		popup.Hide()
		e.choosePackArchive(window)
	})
	folder := widget.NewButtonWithIcon(e.translate("Ordner öffnen"), theme.FolderOpenIcon(), func() {
		popup.Hide()
		e.choosePackFolder(window)
	})
	popup = newUtilityPopup(window, e.translate("Pack laden"), e.translate("Abbrechen"), container.NewVBox(archive, folder))
	popup.Show()
}

func (e *effectsUI) choosePackArchive(window fyne.Window) {
	d := dialog.NewFileOpen(func(f fyne.URIReadCloser, err error) {
		if err != nil {
			e.showPackError(window, "", err)
			return
		}
		if f == nil {
			return
		}
		uri := f.URI()
		_ = f.Close()
		path, err := localFile(uri)
		if err != nil {
			e.showPackError(window, "", err)
			return
		}
		e.enqueuePacks(packLoad{path: path, picked: true, source: window})
	}, window)
	d.SetFilter(storage.NewExtensionFileFilter(extensions([]string{".zip"})))
	d.SetTitleText(e.translate("Pack laden"))
	d.SetConfirmText(e.translate("Öffnen"))
	d.SetDismissText(e.translate("Abbrechen"))
	showFileDialog(d, window, e.prefs, pickShaderPack)
}

func (e *effectsUI) choosePackFolder(window fyne.Window) {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			e.showPackError(window, "", err)
			return
		}
		if uri == nil {
			return
		}
		path, err := localFile(uri)
		if err != nil {
			e.showPackError(window, "", err)
			return
		}
		e.enqueuePacks(packLoad{path: path, picked: true, source: window})
	}, window)
	d.SetTitleText(e.translate("Ordner öffnen"))
	d.SetConfirmText(e.translate("Öffnen"))
	d.SetDismissText(e.translate("Abbrechen"))
	showFileDialog(d, window, e.prefs, pickShaderPack)
}

func (e *effectsUI) importFile(path string) { e.loadPack(path, false, false) }

type packLoad struct {
	path                       string
	restore, picked, automatic bool
	shelfOnly                  bool
	source                     fyne.Window
}

func (e *effectsUI) startup(path string) {
	if path != "" {
		e.importFile(path)
		return
	}
	if path = e.prefs.String("last-pack"); e.catalog.index(path) >= 0 {
		e.loadPack(path, true, false)
		return
	}
	if len(e.catalog.Packs) > 0 {
		e.loadPack(e.catalog.Packs[0].Path, true, false)
		return
	}
	e.showLevels()
}

func (e *effectsUI) persistCatalog() { e.catalog.save(e.prefs) }

func (e *effectsUI) recoveryPack(exclude string) string {
	for _, p := range e.catalog.Packs {
		if !p.unavailable && packPathKey(p.Path) != packPathKey(exclude) {
			return p.Path
		}
	}
	return ""
}

func (e *effectsUI) showLevels() {
	e.levels = true
	e.packName = ""
	if e.renderer != nil {
		e.renderer.ShowLevels()
	}
}

func (e *effectsUI) unloadPack() { e.removePack(e.activePath) }

func (e *effectsUI) removePack(path string) {
	i := e.catalog.index(path)
	if i < 0 {
		return
	}
	e.catalog.Packs = slices.Delete(e.catalog.Packs, i, i+1)
	e.persistCatalog()
	if packPathKey(e.activePath) != packPathKey(path) {
		return
	}
	e.loads++
	e.backlog = nil
	e.loading, e.ready, e.automatic, e.crossFade = false, false, false, false
	e.pack = 0
	e.activePath, e.selected, e.names, e.imported = "", "", nil, nil
	clear(e.rejected)
	e.rotation.reset()
	e.prefs.SetString("last-pack", "")
	e.prefs.SetString("pack-effect", "")
	if e.onSelect != nil {
		e.onSelect()
	}
	if path = e.recoveryPack(""); path != "" {
		e.loadPack(path, true, false)
	} else {
		e.showLevels()
	}
}

func (e *effectsUI) loadPack(path string, restore, picked bool) {
	e.enqueuePacks(packLoad{path: path, restore: restore, picked: picked})
}

func (e *effectsUI) importDrop(paths []string) {
	requests := make([]packLoad, len(paths))
	for i, path := range paths {
		requests[i] = packLoad{path: path, shelfOnly: i > 0}
	}
	e.enqueuePacks(requests...)
}

func (e *effectsUI) enqueuePacks(requests ...packLoad) {
	e.backlog = append(e.backlog, requests...)
	e.advancePackLoads()
}

func (e *effectsUI) advancePackLoads() {
	if e.loading || len(e.backlog) == 0 {
		return
	}
	request := e.backlog[0]
	e.backlog = e.backlog[1:]
	e.pending = request
	e.loading = true
	e.loads++
	load := e.loads
	if !e.ready {
		e.showStatus("Pack wird geladen …")
	}
	go func() {
		abs, err := filepath.Abs(request.path)
		var pack spectrapack.Pack
		if err == nil {
			if canonical, resolveErr := filepath.EvalSymlinks(abs); resolveErr == nil {
				abs = canonical
			}
			pack, err = spectrapack.Open(abs)
		}
		select {
		case <-e.closed:
			return
		default:
		}
		fyne.Do(func() { e.completePack(load, pack, abs, request.restore, request.picked, err) })
	}()
}

func (e *effectsUI) completePack(load uint64, pack spectrapack.Pack, path string, restore, picked bool, err error) {
	if load != e.loads {
		return
	}
	request := e.pending
	e.loading = false
	defer e.advancePackLoads()
	if err != nil {
		if i := e.catalog.index(path); i >= 0 {
			e.catalog.Packs[i].unavailable = true
		} else if i := e.catalog.index(request.path); i >= 0 {
			e.catalog.Packs[i].unavailable = true
		}
		if restore && e.activePath == "" {
			if next := e.recoveryPack(path); next != "" {
				e.backlog = append(e.backlog, packLoad{path: next, restore: true})
			} else {
				e.showLevels()
			}
			return
		}
		if !e.ready {
			e.showStatus("Pack konnte nicht geladen werden")
		}
		if !restore && !request.automatic {
			e.showPackError(e.packNoticeWindow(request.source), path, err)
		}
		return
	}
	if path != request.path && request.path != "" {
		e.mergePackAlias(request.path, path)
	}
	if request.shelfOnly && e.activePath != "" {
		e.catalog.remember(path, pack.Name)
		e.persistCatalog()
	} else {
		e.activatePack(pack, path, restore, request.automatic)
	}
	if picked {
		pickShaderPack.remember(e.prefs, filepath.Dir(path))
	}
	if pack.Skipped > 0 && !restore && !request.automatic && !request.shelfOnly {
		dialog.ShowInformation(e.translate("Pack laden"), fmt.Sprintf(e.translate("%d Effekte konnten nicht importiert werden."), pack.Skipped), e.packNoticeWindow(request.source))
	}
}

func (e *effectsUI) mergePackAlias(alias, path string) {
	i := e.catalog.index(alias)
	if i < 0 || packPathKey(alias) == packPathKey(path) {
		return
	}
	if j := e.catalog.index(path); j >= 0 {
		e.catalog.Packs = slices.Delete(e.catalog.Packs, i, i+1)
	} else {
		e.catalog.Packs[i].Path = path
	}
}

// A pack may finish loading after the detached source window closes.
func (e *effectsUI) packNoticeWindow(source fyne.Window) fyne.Window {
	if source != nil && e.extraWindow != nil && source == e.extraWindow() {
		return source
	}
	return e.window
}

func (e *effectsUI) showPackError(window fyne.Window, path string, err error) {
	header := e.translate("Pack konnte nicht geladen werden")
	reason := err.Error()
	if errors.Is(err, errLocalFile) {
		reason = e.translate(errLocalFile.Error())
	}
	message := fmt.Sprintf("%s: %s", header, reason)
	if path != "" {
		message = fmt.Sprintf("%s\n%s\n\n%s", header, path, reason)
	}
	if window == e.window {
		e.errors.show(message)
	} else {
		showErrorDialog(window, e.translate, message)
	}
}

// finishPack commits the new scope only after the pack has been validated.
func (e *effectsUI) finishPack(pack spectrapack.Pack, path string, restore bool) {
	e.activatePack(pack, path, restore, false)
}

func (e *effectsUI) activatePack(pack spectrapack.Pack, path string, restore, automatic bool) {
	transition := e.ready && e.pack != 0 && e.activePath != "" && e.activePath != path
	entry := e.catalog.remember(path, pack.Name)
	saved := entry.Effect
	if legacy := e.prefs.String("pack-effect"); restore && legacy != "" &&
		packPathKey(e.prefs.String("last-pack")) == packPathKey(path) {
		saved = legacy
	}
	last := entry.cursor

	e.sequence++
	e.pack = e.sequence
	e.ready, e.levels = false, false
	e.activePath, e.packName = path, pack.Name
	e.rotation.reset()
	clear(e.rejected)
	e.names = make([]string, 0, len(pack.Effects))
	e.imported = make(map[string]spectrapack.Effect, len(pack.Effects))
	for _, shader := range pack.Effects {
		base, name := shader.Name, shader.Name
		for n := 2; e.imported[name].Source != ""; n++ {
			name = fmt.Sprintf("%s (%d)", base, n)
		}
		e.names = append(e.names, name)
		e.imported[name] = shader
	}
	e.prefs.SetString("last-pack", path)
	e.prefs.SetString("pack-effect", saved)
	e.persistCatalog()
	if !transition {
		e.showStatus("Effekte werden vorbereitet …")
	}
	e.crossFade = transition

	name := e.names[0]
	if automatic {
		if next := nextEffect(e.names, last, nil); next != "" {
			name = next
		}
	} else if e.imported[saved].Source != "" {
		name = saved
	}
	e.applyEffect(name, automatic)
}
