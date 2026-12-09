package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/lyrics"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/nativevisual"
	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/resume"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/gopxl/beep/v2/speaker"
)

func main() {
	packPath := flag.String("pack", "", "Open a local Spectra ZIP or pack folder on startup")
	language := flag.String("lang", "", "Choose de, en, ja, ko, zh-Hans or zh-Hant for this launch")
	libraryRoot := flag.String("library", "", "Add a local music folder to the library on startup")
	flag.Parse()

	a := app.NewWithID("local.spectraplayer.desktop")
	a.SetIcon(appIcon)
	currentLanguage := a.Preferences().StringWithFallback("language", i18n.Detect())
	if *language != "" {
		currentLanguage = *language
	}
	loc := i18n.New(currentLanguage)
	tr := loc.T
	a.Settings().SetTheme(theme.DarkTheme())
	win := a.NewWindow(playerWindowTitle)
	win.SetMaster()
	engine := player.New()
	defer engine.Close()
	var renderer *nativevisual.Renderer
	var systemMedia mediaUI

	done := make(chan struct{})
	menuLanguage := func(code string) {
		if code == loc.Language {
			return
		}
		a.Preferences().SetString("language", code)
		dialog.ShowInformation(tr("Sprache"), tr("Die neue Sprache wird beim nächsten Start verwendet."), win)
	}
	const bookmarkKey = "playback-bookmark-v1"
	prefs := a.Preferences()
	volumeControl, volume, setVideoVolumeMode := newVolumeControl(prefs, tr("Lautstärke"), tr("Video-Lautstärke"), engine.SetVolume, engine.SetVideoVolume)
	savedBookmark := resume.Decode(prefs.String(bookmarkKey))
	pendingBookmark := savedBookmark
	var lastCheckpoint time.Time
	savePosition := func(state player.Snapshot) {
		if state.Path == "" {
			return // Closing the app without starting playback must not erase the bookmark.
		}
		b := resume.Capture(state.Path, state.Position, state.Duration, state.Finished || state.Error != "")
		if b != savedBookmark {
			if b.Path == "" {
				prefs.RemoveValue(bookmarkKey)
			} else if data, err := json.Marshal(b); err == nil {
				prefs.SetString(bookmarkKey, string(data))
			}
			savedBookmark = b
		}
		lastCheckpoint = time.Now()
	}

	started := false
	load := func(path string) error {
		if !started {
			if err := speaker.Init(player.Rate, player.Rate.N(45*time.Millisecond)); err != nil {
				return audioOutputError{fmt.Errorf("%s: %w", tr("Audioausgabe konnte nicht gestartet werden"), err)}
			}
			started = true
			speaker.Play(engine)
		}
		if err := engine.LoadFrom(path, pendingBookmark.At(path)); err != nil {
			return err
		}
		pendingBookmark = resume.Bookmark{}
		state := engine.Snapshot()
		setVideoVolumeMode(state.Video != nil)
		savePosition(state)
		return nil
	}
	dialogs := &errorDialogs{window: win, tr: tr}
	queue := newQueue(win, a.Preferences(), engine, load, done, loc, dialogs)
	queue.labels = newTrackLabels(done, medialib.Metadata)

	effects := newEffects(win, a.Preferences(), tr, done, dialogs)
	visuals := newVisualOutput(a, tr)
	video := newVideoPresentation(visuals, tr, engine.MediaPosition, func(suspended bool) {
		if renderer != nil {
			renderer.SetSuspended(suspended)
		}
	})
	subtitles := newVideoSubtitles(visuals, func(err error) {
		dialogs.show(fmt.Sprintf("%s: %v", tr("Untertitel konnten nicht geladen werden"), err))
	})
	effects.extraWindow = func() fyne.Window { return visuals.window }
	visualNotice := widget.NewLabel("")
	visualNotice.Truncation = fyne.TextTruncateEllipsis
	visualNotice.Hide()
	effects.onSelect = visualNotice.Hide

	nowPlaying := newNowPlaying(tr("Datei öffnen oder hierher ziehen"))
	nowPlaying.setWindowTitle = win.SetTitle
	progress := widget.NewLabel("0:00 / –")
	audioNotice := widget.NewLabel("")
	audioNotice.Truncation = fyne.TextTruncateEllipsis
	audioNotice.Hide()
	seek := widget.NewSlider(0, 1)
	seek.Step = .0005
	seek.Disable()
	seeking, updatingSeek := false, false
	seekTo := func(position float64) {
		queue.cancelAdvance()
		if err := engine.Seek(position); err != nil {
			dialog.ShowError(err, win)
		} else {
			savePosition(engine.Snapshot())
		}
	}
	seek.OnChanged = func(float64) {
		if !updatingSeek {
			seeking = true
		}
	}
	seek.OnChangeEnded = func(value float64) {
		if updatingSeek {
			return
		}
		seeking = false
		seekTo(engine.Snapshot().Duration * value)
	}

	toggle := widget.NewButtonWithIcon(tr("Play"), theme.MediaPlayIcon(), queue.toggle)
	previousTrack := widget.NewButtonWithIcon(tr("Zurück"), theme.MediaSkipPreviousIcon(), queue.previous)
	nextTrack := widget.NewButtonWithIcon(tr("Weiter"), theme.MediaSkipNextIcon(), queue.next)
	stopPlayback := func() {
		queue.cancelAdvance()
		if err := engine.Stop(); err != nil {
			dialog.ShowError(err, win)
		} else {
			savePosition(engine.Snapshot())
		}
	}

	reactivityGain := min(2.5, max(0, prefs.FloatWithFallback("reactivity", 1.25)))
	toggle.Importance = widget.HighImportance
	// Keep adjacent controls in place when Play changes to the longer Pause label.
	pauseSize := widget.NewButtonWithIcon(tr("Pause"), theme.MediaPauseIcon(), nil).MinSize()
	playbackSize := toggle.MinSize().Max(pauseSize)
	toggleSlot := container.NewGridWrap(playbackSize, toggle)
	previousTrack.Importance, nextTrack.Importance = widget.LowImportance, widget.LowImportance
	progress.SizeName = theme.SizeNameCaptionText
	// Keep the track readable when a compact window gives the controls most
	// of the transport row. The position slider takes the remaining width.
	track := nowPlaying.content()
	trackSlot := container.NewGridWrap(fyne.NewSize(220, track.MinSize().Height), track)
	timeline := container.NewBorder(nil, nil, trackSlot, progress, seek)
	// Keep the transport in one consistent location, regardless of sidebar tab or selection.
	playbackModes := container.NewHBox(queue.shuffle, widget.NewLabel(tr("Wiederholen")), queue.repeat)
	transport := container.NewHBox(previousTrack, toggleSlot, nextTrack, widget.NewSeparator(), volumeControl,
		widget.NewSeparator(), playbackModes)
	bottom := container.NewVBox(widget.NewSeparator(), audioNotice, timeline, transport)
	showReactivity := func(window fyne.Window) {
		mix := widget.NewSlider(0, 2.5)
		mix.Step = .05
		mix.SetValue(reactivityGain)
		mixValue := widget.NewLabel(fmt.Sprintf("%.0f %%", mix.Value*100))
		mix.OnChangeEnded = func(value float64) { prefs.SetFloat("reactivity", value) }
		mix.OnChanged = func(value float64) {
			reactivityGain = value
			mixValue.SetText(fmt.Sprintf("%.0f %%", value*100))
			if renderer != nil {
				renderer.SetGain(value)
			}
		}
		popup := newUtilityPopup(window, tr("Reaktivität"), tr("Schließen"), container.NewVBox(
			widget.NewLabel(tr("Wie stark die Visuals auf die Musik reagieren.")),
			container.NewBorder(nil, nil, nil, mixValue, mix),
		))
		popup.Show()
	}
	surface := newVisualControls(win, visuals.main.content, func() *fyne.Menu { return visuals.contextMenu(win, nil) })
	visualPane := container.NewBorder(nil, visualNotice, nil, nil, surface)
	libraryDir := ""
	if uri := a.Storage().RootURI(); uri != nil {
		libraryDir = filepath.FromSlash(uri.Path())
	}
	musicLibrary := newLibrary(win, queue, libraryDir, tr)
	saved := newSavedLists(win, queue, tr)
	refreshTrackLabels := func() {
		queue.list.Refresh()
		saved.details.Refresh()
		if e := saved.editor; e != nil {
			e.list.Refresh()
		}
	}
	musicLibrary.onCatalogChanged = func(index medialib.SearchIndex) {
		queue.labels.useCatalog(index)
		refreshTrackLabels()
	}
	saved.librarySearch = func(query string) []medialib.Track { return musicLibrary.searchIndex.Search(query) }
	musicLibrary.playlistItems = func(paths []string) []*fyne.MenuItem {
		return saved.addTrackItems(paths, musicLibrary.setStatus)
	}
	lyricsView := newLyricsUI(engine, tr, seekTo, done, a.Preferences())
	if libraryDir != "" {
		lyricsView.provider = lyrics.NewLRCLIBWithCache(filepath.Join(libraryDir, "lyrics-cache", "lrclib-v1"))
	}
	libraryTab := container.NewTabItem(tr("Bibliothek"), musicLibrary.panel())
	lyricsTab := container.NewTabItem(tr("Songtexte"), lyricsView.panel())
	sidebar := container.NewAppTabs(
		container.NewTabItem(tr("Warteschlange"), queue.panel()),
		libraryTab,
		container.NewTabItem(tr("Playlists"), saved.panel()),
		lyricsTab,
	)
	layout := container.NewHSplit(visualPane, sidebar)
	const splitPref = "visuals-main-split"
	splitOffset := prefs.FloatWithFallback(splitPref, .65)
	if splitOffset < 0 || splitOffset > 1 {
		splitOffset = .65
	}
	layout.Offset = splitOffset
	sidebar.OnSelected = func(tab *container.TabItem) {
		lyricsView.setVisible(sidebar.Visible() && tab == lyricsTab)
	}
	seekRelative := func(seconds float64) {
		state := engine.Snapshot()
		if state.Duration > 0 {
			seekTo(state.Position + seconds)
		}
	}
	ctrl, alt := fyne.KeyModifierControl, fyne.KeyModifierAlt
	lyricsView.caption = visuals.showLyrics
	captions := fyne.NewMenuItem(tr("Songtext über Visuals"), nil)
	captions.Checked = prefs.Bool("lyrics-overlay")
	preview := fyne.NewMenuItem(tr("Nächste Songzeile im Overlay"), nil)
	preview.Checked = prefs.Bool("lyrics-overlay-next")
	showSidebar := command(tr("Seitenleiste anzeigen"), fyne.KeyB, ctrl|fyne.KeyModifierShift, nil)
	showSidebar.Checked = true
	var menu *fyne.MainMenu
	setSidebarVisible := func(visible bool) {
		if visible {
			sidebar.Show()
		} else {
			sidebar.Hide()
			win.Canvas().Unfocus()
		}
		showSidebar.Checked = visible
		layout.Refresh()
		lyricsView.setVisible(visible && sidebar.Selected() == lyricsTab)
		menu.Refresh()
	}
	showSidebar.Action = func() { setSidebarVisible(!sidebar.Visible()) }
	rotationItem := effects.rotationMenu()
	transitionItem := transitionMenu(win, prefs, tr, func(style nativevisual.Transition) {
		if renderer != nil {
			renderer.SetTransition(style)
		}
	})
	quality := qualityMenu(win, prefs, tr, func(q nativevisual.Quality) {
		if renderer != nil {
			renderer.SetQuality(q)
		}
	})
	resetLyrics := fyne.NewMenuItem(tr("Songtext-Position zurücksetzen"), visuals.resetLyricPlacement)
	var refreshVisualMenu func()
	visualOptions := func(window fyne.Window, fullscreen *fyne.MenuItem, menuBar bool) []*fyne.MenuItem {
		var base []*fyne.MenuItem
		if menuBar {
			base = append(base, showSidebar)
		}
		if fullscreen == nil {
			openWindow, openFullscreen := visualWindowItems(visuals.showsVideo(detachedPicture), tr, ctrl, visuals.openWindow, visuals.openFullscreen)
			base = append(base, openWindow, openFullscreen)
		} else {
			base = append(base, fullscreen)
		}
		target := mainPicture
		if window == visuals.window {
			target = detachedPicture
		}
		source := video.source
		base = append(base, video.hardwareDecodeMenuItems()...)
		showingVideo := visuals.showsVideo(target)
		state := engine.Snapshot()
		return visualPlaybackItems(base, source != nil, showingVideo, tr, func() {
			if video.source == source {
				video.choosePicture(target, !showingVideo)
			}
		},
			func() *fyne.MenuItem {
				if state.Video == nil || state.Video != video.source {
					return nil
				}
				return audioTrackMenu(state.Video.AudioTracks(), state.AudioTrack, tr, func(index int) {
					if engine.Snapshot().Video != state.Video {
						return
					}
					if err := engine.SetVideoAudioTrack(state.Video, index); err != nil {
						dialog.ShowError(err, window)
						return
					}
					refreshVisualMenu()
				})
			},
			func() *fyne.MenuItem { return subtitles.menuItem(tr) },
			func() []*fyne.MenuItem {
				var items []*fyne.MenuItem
				if effects.canChooseEffect() {
					label := visualMenuHeading(joinContext(tr("Effekt wählen"), effects.selectionLabel()), window.Canvas().Size().Width)
					items = append(items, fyne.NewMenuItem(label, func() { effects.chooseEffectIn(window) }))
				}
				next := nextEffect(effects.names, effects.selected, effects.rejected)
				return append(items,
					sidebarAction(tr("Nächster Effekt"), next != "" && !effects.loading, func() { effects.selectEffect(next) }),
					rotationItem, effects.rotationScopeMenu(window), transitionItem, quality.item,
					fyne.NewMenuItem(tr("Reaktivität"), func() { showReactivity(window) }),
					fyne.NewMenuItemSeparator(),
					sidebarAction(tr("Effekt-Packs"), !effects.loading, func() { effects.showPacksIn(window) }),
					sidebarAction(tr("Pack hinzufügen"), !effects.loading, func() { effects.choosePackIn(window) }),
					fyne.NewMenuItemSeparator(),
					captions, preview, resetLyrics,
				)
			},
		)
	}
	visuals.contextMenu = func(window fyne.Window, fullscreen *fyne.MenuItem) *fyne.Menu {
		return fyne.NewMenu(tr("Visuals"), visualOptions(window, fullscreen, false)...)
	}
	visualMenu := fyne.NewMenu(tr("Visuals"), visualOptions(win, nil, true)...)
	menu = fyne.NewMainMenu(
		fyne.NewMenu(tr("Datei"),
			command(tr("Datei öffnen"), fyne.KeyO, ctrl, queue.chooseTrack),
			command(tr("Bibliothek durchsuchen"), fyne.KeyF, ctrl, func() {
				if !sidebar.Visible() {
					setSidebarVisible(true)
				}
				sidebar.Select(libraryTab)
				win.Canvas().Focus(musicLibrary.search)
			}),
			fyne.NewMenuItemSeparator(),
			quitCommand(tr("Beenden"), ctrl, win.Close)),
		fyne.NewMenu(tr("Wiedergabe"),
			command(tr("Play / Pause"), fyne.KeySpace, 0, queue.toggle),
			fyne.NewMenuItem(tr("Stop"), stopPlayback),
			fyne.NewMenuItemSeparator(),
			command(tr("Zurück"), fyne.KeyPageUp, ctrl, queue.previous),
			command(tr("Nächster Titel"), fyne.KeyPageDown, ctrl, queue.next),
			command(tr("10 Sekunden zurück"), fyne.KeyLeft, alt, func() { seekRelative(-10) }),
			command(tr("10 Sekunden vor"), fyne.KeyRight, alt, func() { seekRelative(10) })),
		visualMenu,
		languageMenu(loc, menuLanguage),
	)
	refreshVisualMenu = func() {
		visualMenu.Items = visualOptions(win, nil, true)
		menu.Refresh()
	}
	video.refreshMenu = func() {
		subtitles.update(video.source, visuals.wantsVideo(), engine.MediaPosition())
		refreshVisualMenu()
	}
	subtitles.refreshMenu = refreshVisualMenu
	captions.Action = func() {
		captions.Checked = !captions.Checked
		lyricsView.setOverlay(captions.Checked)
		menu.Refresh()
	}
	preview.Action = func() {
		preview.Checked = !preview.Checked
		lyricsView.setPreview(preview.Checked)
		menu.Refresh()
	}
	win.SetMainMenu(menu)
	lyricsView.setPreview(preview.Checked)
	if captions.Checked {
		lyricsView.setOverlay(true)
	}
	win.SetContent(container.NewPadded(container.NewBorder(nil, bottom, nil, nil, layout)))
	geometry := restoreWindowSize(win, prefs, "main-window-size", fyne.NewSize(1180, 735))
	win.SetOnDropped(func(_ fyne.Position, files []fyne.URI) {
		if saved.acceptDropped(files) {
			return
		}
		if win.Canvas().Overlays().Top() != nil {
			return
		}
		go func() {
			packs, paths := classifyDrop(files)
			fyne.Do(func() {
				select {
				case <-queue.closed:
					return
				default:
				}
				if len(packs) > 0 {
					effects.importDrop(packs)
				}
				if len(paths) > 0 {
					queue.addInput(paths, queueImportFromDrop)
				}
			})
		}()
	})
	win.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) {
		if dialogs.handleKey(e) {
			return
		}
		// Fyne advertises the menu shortcut but only dispatches modified keys as
		// shortcuts. This fallback runs only when no text field or widget has focus.
		if e.Name == fyne.KeySpace {
			queue.toggle()
		}
	})

	win.SetOnClosed(func() {
		queue.cancelAdvance()
		geometry.save(win)
		if layout.Offset != splitOffset {
			prefs.SetFloat(splitPref, layout.Offset)
		}
		subtitles.stop()
		video.close()
		visuals.closeWindow()
		systemMedia.close()
		lyricsView.stopLookup()
		savePosition(engine.Snapshot())
		close(done)
		if renderer != nil {
			renderer.Close()
		}
	})
	win.Show()
	systemMedia.stop, systemMedia.seek, systemMedia.volume = stopPlayback, seekTo, volume
	systemMedia.open(win)
	var err error
	renderer, err = nativevisual.New(engine.Snapshot)
	var frames <-chan nativevisual.Frame
	var renderErrors <-chan error
	if err != nil {
		log.Printf("Visualizer initialization: %v", err)
		visuals.showStatus(tr("Visualisierung nicht verfügbar (OpenGL 3.3 nötig)."))
	} else {
		frames, renderErrors = renderer.Frames(), renderer.Errors()
		renderer.SetGain(reactivityGain)
		effects.renderer = renderer
		renderer.SetTransition(preferredTransition(prefs))
		renderer.SetQuality(preferredQuality(prefs))
		effects.onStatus = visuals.showStatus
	}

	go func() {
		timer := time.NewTicker(120 * time.Millisecond)
		defer timer.Stop()
		last := player.Snapshot{}
		var queued atomic.Bool
		var latestFrame atomic.Pointer[nativevisual.Frame]
		for {
			select {
			case <-done:
				return
			case err := <-renderErrors:
				fyne.Do(func() {
					log.Printf("Visualizer: %v", err)
					var qualityError *nativevisual.QualityError
					if errors.As(err, &qualityError) {
						if preferredQuality(prefs) == qualityError.Requested {
							quality.choose(qualityError.Active)
							visualNotice.SetText(tr("Auflösung nicht verfügbar. Die bisherige Auflösung bleibt aktiv."))
							visualNotice.Show()
						}
						return
					}
					var effectError *nativevisual.EffectError
					if errors.As(err, &effectError) {
						if effects.rejectEffect(effectError.Pack, effectError.Requested, effectError.Active) {
							message := tr("Effekt %q nicht verfügbar.")
							if effectError.Active != "" {
								message = tr("Effekt %q nicht verfügbar. Vorheriger Effekt läuft weiter.")
							}
							visualNotice.SetText(fmt.Sprintf(message, effectError.Requested))
							visualNotice.Show()
						}
						return
					}
					visuals.showStatus(tr("Visualisierung nicht verfügbar."))
				})
			case next := <-frames:
				latestFrame.Store(&next)
				if queued.CompareAndSwap(false, true) {
					fyne.Do(func() {
						queued.Store(false)
						next := latestFrame.Swap(nil)
						if visuals.wantsShaders() && next != nil && effects.acceptFrame(next.Pack) {
							visuals.showFrame(next.Image)
						}
					})
				}
			case <-timer.C:
				fyne.Do(func() {
					systemMedia.drain(queue)
					if queue.labels.collect() {
						refreshTrackLabels()
					}
					current := engine.Snapshot()
					video.update(current)
					subtitles.update(video.source, visuals.wantsVideo(), current.Position)
					nowPlaying.trackChanged(current, done, engine.Snapshot, func(state player.Snapshot) {
						systemMedia.publish(queue, state, nowPlaying.tags)
					})
					systemMedia.publish(queue, current, nowPlaying.tags)
					previous := last
					last = current
					if (current.Playing && time.Since(lastCheckpoint) >= 5*time.Second) ||
						(!current.Playing && (previous.Playing || current.Finished != previous.Finished)) {
						savePosition(current)
					}
					queue.tick(current)
					lyricsView.tick(current)
					effects.tickRotation(time.Now(), current.Playing)
					if current.Path != previous.Path {
						if current.Path == "" {
							progress.SetText("0:00 / –")
						}
						if current.Duration > 0 {
							seek.Enable()
						} else {
							seek.Disable()
						}
					}
					if current.Playing != previous.Playing || current.Path != previous.Path {
						if current.Playing {
							toggle.SetText(tr("Pause"))
							toggle.SetIcon(theme.MediaPauseIcon())
						} else {
							toggle.SetText(tr("Play"))
							toggle.SetIcon(theme.MediaPlayIcon())
						}
					}
					if current.Duration > 0 && (current.Position != previous.Position || current.Duration != previous.Duration || current.Path != previous.Path) {
						if !seeking {
							updatingSeek = true
							seek.SetValue(current.Position / current.Duration)
							updatingSeek = false
						}
						progress.SetText(formatTime(current.Position) + " / " + formatTime(current.Duration))
					}
					if current.Error != previous.Error {
						if current.Error != "" {
							audioNotice.SetText(tr("Audiofehler:") + " " + current.Error)
							audioNotice.Show()
						} else {
							audioNotice.Hide()
						}
					}
				})
			}
		}
	}()
	effects.startup(*packPath)
	if *libraryRoot != "" {
		sidebar.Select(libraryTab)
	}
	musicLibrary.restoreCached(func() {
		if *libraryRoot != "" {
			musicLibrary.addRoot(*libraryRoot, true)
		}
	})
	if flag.NArg() > 0 {
		queue.addInput(flag.Args(), queueImportIfIdle)
	}

	a.Run()
	if started {
		speaker.Close()
	}
}

func formatTime(value float64) string {
	s := int(value)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
