package main

import (
	"strings"

	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

const playerWindowTitle = "Spectra Player"

type nowPlaying struct {
	setWindowTitle func(string)
	title          *widget.Label
	empty          string
	path           string
	request        uint64
	tags           medialib.Track
}

func newNowPlaying(empty string) *nowPlaying {
	title := widget.NewLabelWithStyle(empty, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis
	return &nowPlaying{title: title, empty: empty}
}

func (n *nowPlaying) content() fyne.CanvasObject {
	return n.title
}

func (n *nowPlaying) trackChanged(state player.Snapshot, done <-chan struct{}, current func() player.Snapshot, onTags func(player.Snapshot)) {
	if n.path == state.Path {
		return
	}
	n.path = state.Path
	n.request++
	n.tags = medialib.Track{}
	n.apply(state.Title)
	if state.Path == "" {
		return
	}
	path, revision := state.Path, n.request
	go func() {
		tags := medialib.Metadata(path)
		select {
		case <-done:
			return
		default:
		}
		fyne.Do(func() {
			select {
			case <-done:
				return
			default:
			}
			latest := current()
			if revision != n.request || latest.Path != path {
				return
			}
			n.tags = tags
			n.apply(latest.Title)
			onTags(latest)
		})
	}()
}

func (n *nowPlaying) apply(fallback string) {
	title := strings.TrimSpace(n.tags.Title)
	if title == "" {
		title = fallback
	}
	if n.setWindowTitle != nil {
		// Put the track first so it is still visible in short taskbar labels.
		n.setWindowTitle(joinContext(title, playerWindowTitle))
	}
	if title == "" {
		title = n.empty
	}
	n.title.SetText(joinContext(title, trackDetails(n.tags)))
}

func trackDetails(tags medialib.Track) string {
	artist, album := strings.TrimSpace(tags.Artist), strings.TrimSpace(tags.Album)
	if artist == "" {
		return album
	}
	if album == "" {
		return artist
	}
	return artist + " · " + album
}

// joinContext keeps the primary label first so it survives truncation.
func joinContext(primary, secondary string) string {
	switch {
	case primary == "":
		return secondary
	case secondary == "":
		return primary
	default:
		return primary + " · " + secondary
	}
}
