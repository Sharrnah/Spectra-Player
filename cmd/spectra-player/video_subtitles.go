package main

import (
	"context"
	"fmt"
	"strings"

	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const noVideoSubtitle = -2

// All fields except an immutable load result are used only on the Fyne thread.
type videoSubtitles struct {
	output      *visualOutput
	reportError func(error)
	refreshMenu func()
	dispatch    func(func())
	source      *videomedia.Source
	options     []videomedia.SubtitleOption
	cues        videomedia.Subtitles
	cancel      context.CancelFunc
	position    float64
	selected    int
	visible     bool
}

func newVideoSubtitles(output *visualOutput, reportError func(error)) *videoSubtitles {
	return &videoSubtitles{
		output: output, reportError: reportError,
		dispatch: fyne.Do, selected: noVideoSubtitle,
	}
}

func (v *videoSubtitles) update(source *videomedia.Source, videoVisible bool, pos float64) {
	videoVisible = videoVisible && source != nil
	changed := v.source != source || v.visible != videoVisible
	if v.source != source {
		v.stop()
		v.source, v.options = source, nil
		v.selected, v.cues = noVideoSubtitle, videomedia.Subtitles{}
		if source != nil {
			v.options = source.SubtitleOptions()
		}
	}
	v.position, v.visible = pos, videoVisible
	v.showCue()
	if changed {
		v.refresh()
	}
}

func (v *videoSubtitles) showCue() {
	text := ""
	if v.visible {
		text = v.cues.At(v.position)
	}
	v.output.showVideoSubtitle(v.visible, text)
}

func (v *videoSubtitles) refresh() {
	if v.refreshMenu != nil {
		v.refreshMenu()
	}
}

func (v *videoSubtitles) stop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

func (v *videoSubtitles) selectTrack(index int) {
	if v.selected == index || v.source == nil {
		return
	}
	v.stop()
	v.selected, v.cues = index, videomedia.Subtitles{}
	v.showCue()
	v.refresh()
	if index == noVideoSubtitle {
		return
	}
	source := v.source
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	go func() {
		cues, err := source.LoadSubtitles(ctx, index)
		if ctx.Err() != nil {
			return
		}
		v.dispatch(func() {
			if ctx.Err() != nil {
				return
			}
			v.stop()
			if err != nil {
				v.selected = noVideoSubtitle
				v.refresh()
				if v.visible && v.reportError != nil {
					v.reportError(err)
				}
				return
			}
			v.cues = cues
			v.showCue()
			v.refresh()
		})
	}()
}

func (v *videoSubtitles) menuItem(tr func(string) string) *fyne.MenuItem {
	if !v.visible || len(v.options) == 0 {
		return nil
	}
	source := v.source
	selectHere := func(index int) {
		// A popup can survive a queue advance; stream numbers are clip-local.
		if source == v.source && v.visible {
			v.selectTrack(index)
		}
	}
	off := fyne.NewMenuItem(tr("Untertitel aus"), func() { selectHere(noVideoSubtitle) })
	off.Checked = v.selected == noVideoSubtitle
	items := []*fyne.MenuItem{off}
	labels := make([]string, len(v.options))
	counts := make(map[string]int, len(v.options))
	for i, option := range v.options {
		label := videoTrackLabel(option.Title, option.Language, fmt.Sprintf(tr("Spur %d"), i+1))
		if option.Index == videomedia.SidecarSubtitleIndex {
			label = fmt.Sprintf(tr("Externe Untertitel: %s"), label)
		}
		if !option.Supported {
			label = fmt.Sprintf(tr("%s (nicht unterstützt)"), label)
		}
		labels[i] = label
		counts[label]++
	}
	for i, option := range v.options {
		label := labels[i]
		if counts[label] > 1 {
			label = fmt.Sprintf("%s · %d", label, i+1)
		}
		item := fyne.NewMenuItem(label, func() { selectHere(option.Index) })
		item.Checked = option.Index == v.selected
		item.Disabled = !option.Supported
		items = append(items, item)
	}
	menu := fyne.NewMenuItem(tr("Untertitel"), nil)
	menu.ChildMenu = fyne.NewMenu("", items...)
	return menu
}

func videoTrackLabel(title, lang, fallback string) string {
	title = strings.Join(strings.Fields(title), " ")
	if i := nthRuneOffset(title, 64); i >= 0 {
		title = title[:i] + "…"
	}
	lang = strings.Join(strings.Fields(lang), "")
	// ffprobe uses three-letter ISO 639 codes, but BCP 47 tags can also appear.
	// Keep an unknown or malformed label from dominating the context menu.
	if tag, err := language.Parse(lang); err == nil && tag != language.Und {
		lang = display.Self.Name(tag)
		if i := nthRuneOffset(lang, 24); i >= 0 {
			lang = lang[:i] + "…"
		}
	} else {
		lang = ""
	}
	switch {
	case title != "" && lang != "" && !strings.EqualFold(title, lang):
		return title + " · " + lang
	case title != "":
		return title
	case lang != "":
		return lang
	default:
		return fallback
	}
}

func nthRuneOffset(text string, n int) int {
	for i := range text {
		if n == 0 {
			return i
		}
		n--
	}
	return -1
}
