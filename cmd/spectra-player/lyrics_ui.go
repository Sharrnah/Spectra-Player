package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"example.local/spectra-player/internal/lyrics"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

type lyricsUI struct {
	engine   *player.Engine
	tr       func(string) string
	seek     func(float64)
	done     <-chan struct{}
	prefs    fyne.Preferences
	provider lyrics.Finder
	visible  bool
	overlay  bool
	preview  bool
	caption  func(current, next string)
	cancel   context.CancelFunc
	online   *widget.Check

	path          string
	revision      uint64
	active        int
	doc           lyrics.Lyrics
	status, plain *widget.Label
	lines         *lyricList
	follow        *widget.Check
	reload        *widget.Button
	textPane      *lyricScroller
}

func newLyricsUI(engine *player.Engine, translate func(string) string, seek func(float64), done <-chan struct{}, prefs fyne.Preferences) *lyricsUI {
	return &lyricsUI{engine: engine, tr: translate, seek: seek, done: done, active: -1, prefs: prefs, provider: lyrics.NewLRCLIB(), preview: prefs.Bool("lyrics-overlay-next")}
}

func (l *lyricsUI) panel() fyne.CanvasObject {
	l.status = widget.NewLabel(l.tr("Spiele einen Titel, um den Songtext zu sehen."))
	l.status.Wrapping = fyne.TextWrapWord
	l.plain = widget.NewLabel("")
	l.plain.Wrapping = fyne.TextWrapWord
	l.plain.Selectable = true
	l.textPane = newLyricScroller(func(width float32) {
		l.plain.Resize(fyne.NewSize(width, l.plain.Size().Height))
	})
	l.textPane.body.Add(l.plain)
	l.textPane.view.Hide()
	l.reload = widget.NewButton(l.tr("Neu laden"), func() {
		if l.cancel == nil {
			l.load(l.engine.Snapshot().Path)
		}
	})
	l.reload.Disable()
	l.lines = newLyricList()
	l.lines.view.Hide()
	l.follow = widget.NewCheck(l.tr("Mitlaufen"), func(enabled bool) {
		if enabled {
			l.lines.follow()
		}
	})
	l.follow.SetChecked(true)
	l.follow.Disable()
	l.online = widget.NewCheck(l.tr("Online suchen (LRCLIB)"), nil)
	l.online.SetChecked(l.prefs.BoolWithFallback("lyrics-online", true))
	l.online.OnChanged = func(online bool) {
		l.prefs.SetBool("lyrics-online", online)
		if l.inUse() {
			l.load(l.engine.Snapshot().Path)
		}
	}
	controls := container.NewVBox(container.NewHBox(l.follow, l.reload), l.online)
	return container.NewBorder(l.status, controls, nil, nil, container.NewStack(l.lines.view, l.textPane.view))
}

func (l *lyricsUI) inUse() bool { return l.visible || l.overlay }

func (l *lyricsUI) setVisible(visible bool) {
	wasInUse := l.inUse()
	l.visible = visible
	l.updateUse(wasInUse)
}

func (l *lyricsUI) setOverlay(enabled bool) {
	wasInUse := l.inUse()
	l.overlay = enabled
	l.prefs.SetBool("lyrics-overlay", enabled)
	l.updateUse(wasInUse)
	l.publishCaption()
}

func (l *lyricsUI) setPreview(enabled bool) {
	l.preview = enabled
	l.prefs.SetBool("lyrics-overlay-next", enabled)
	l.publishCaption()
}

func (l *lyricsUI) updateUse(wasInUse bool) {
	if l.inUse() == wasInUse {
		return
	}
	if l.inUse() {
		l.load(l.engine.Snapshot().Path)
	} else {
		l.stopLookup()
	}
}

func (l *lyricsUI) publishCaption() {
	if l.caption == nil {
		return
	}
	current, next := "", ""
	if l.overlay && l.active >= 0 && l.active < len(l.doc.Lines) {
		current = strings.TrimSpace(l.doc.Lines[l.active].Text)
		if l.preview {
			for _, line := range l.doc.Lines[l.active+1:] {
				next = strings.TrimSpace(line.Text)
				if next != "" {
					break
				}
			}
		}
	}
	l.caption(current, next)
}

func (l *lyricsUI) stopLookup() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	l.revision++
}

func (l *lyricsUI) load(path string) {
	l.stopLookup()
	l.path = path
	revision := l.revision
	l.doc, l.active = lyrics.Lyrics{}, -1
	l.lines.setLines(nil)
	l.lines.view.Hide()
	l.textPane.view.Hide()
	l.publishCaption()
	l.follow.Disable()
	if path == "" {
		l.reload.Disable()
		l.status.SetText(l.tr("Spiele einen Titel, um den Songtext zu sehen."))
		return
	}
	l.reload.Disable()
	l.status.SetText(l.tr("Suche lokalen Songtext …"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	l.cancel = cancel
	duration := l.engine.Snapshot().Duration
	var provider lyrics.Finder
	if l.online.Checked && l.inUse() {
		provider = l.provider
	}
	isCurrent := func() bool {
		select {
		case <-l.done:
			return false
		default:
		}
		return l.inUse() && l.revision == revision && l.engine.Snapshot().Path == path
	}
	go func() {
		defer cancel()
		doc, remote, err := lyrics.Resolve(ctx, path, duration, provider, func() {
			fyne.Do(func() {
				if isCurrent() {
					l.status.SetText(l.tr("Prüfe Songtexte von LRCLIB …"))
				}
			})
		})
		select {
		case <-l.done:
			return
		default:
		}
		fyne.Do(func() {
			if !isCurrent() {
				return
			}
			l.cancel = nil
			l.reload.Enable()
			switch {
			case errors.Is(err, lyrics.ErrMissing):
				l.status.SetText(l.tr("Kein lokaler Songtext. Lege eine gleichnamige .lrc- oder .txt-Datei neben den Titel."))
			case errors.Is(err, lyrics.ErrMissingTrackTags):
				l.status.SetText(l.tr("Kein lokaler Songtext. Online-Suche braucht Titel und Interpret in den Dateitags sowie eine bekannte Dauer."))
			case errors.Is(err, lyrics.ErrNoOnlineLyrics):
				l.status.SetText(l.tr("Kein passender Songtext bei LRCLIB."))
			case errors.Is(err, lyrics.ErrInstrumental):
				l.status.SetText(l.tr("Instrumental · LRCLIB"))
			case errors.Is(err, lyrics.ErrOnlineCooldown):
				l.status.SetText(l.tr("Online-Suche vorübergehend pausiert. Lokale Songtexte bleiben verfügbar."))
			case err != nil && remote:
				l.status.SetText(l.tr("Songtext-Suche bei LRCLIB gerade nicht möglich."))
			case err != nil:
				l.status.SetText(l.tr("Songtext konnte nicht gelesen werden."))
			default:
				l.showLyrics(doc, remote)
			}
		})
	}()
}

func (l *lyricsUI) showLyrics(doc lyrics.Lyrics, remote bool) {
	l.doc = doc
	suffix := ""
	if remote {
		suffix = " · LRCLIB"
	}
	if len(doc.Lines) == 0 {
		l.status.SetText(l.tr("Songtext ohne Zeitmarken") + suffix)
		l.plain.SetText(doc.Plain)
		l.textPane.scroll.ScrollToTop()
		l.textPane.scroll.Refresh()
		l.textPane.view.Show()
		return
	}
	l.status.SetText(l.tr("Synchronisiert · Zeile anklicken zum Springen") + suffix)
	path := l.path
	rows := make([]*lyricRow, len(doc.Lines))
	for i, line := range doc.Lines {
		at := line.At.Seconds()
		rows[i] = newLyricRow(formatTime(at), line.Text, func() {
			state := l.engine.Snapshot()
			if state.Path != path || state.Duration <= 0 || at >= state.Duration {
				return
			}
			l.seek(at)
			l.tick(l.engine.Snapshot())
		})
	}
	l.lines.setLines(rows)
	l.follow.Enable()
	l.lines.view.Show()
	l.tick(l.engine.Snapshot())
}

func (l *lyricsUI) tick(state player.Snapshot) {
	if !l.inUse() {
		return
	}
	if state.Path != l.path {
		l.load(state.Path)
		return
	}
	if len(l.doc.Lines) == 0 {
		return
	}
	index := l.doc.IndexAt(time.Duration(state.Position * float64(time.Second)))
	if index == l.active {
		return
	}
	l.active = index
	l.lines.mark(index)
	l.publishCaption()
	if index >= 0 && l.follow.Checked {
		l.lines.follow()
	}
}
