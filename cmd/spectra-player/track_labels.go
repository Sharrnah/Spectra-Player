package main

import (
	"container/list"
	"path/filepath"
	"strings"

	"example.local/spectra-player/internal/medialib"
)

const (
	maxTrackLabelReads  = 32
	trackLabelCacheSize = 2048
)

type trackLabelResult struct {
	path string
	text string
}

// The lists bind only visible rows. Serve indexed paths immediately; for
// other paths, queue bounded reads on one worker and use filenames until ready.
// Everything except work runs on the Fyne UI goroutine.
type trackLabels struct {
	catalog      medialib.SearchIndex
	catalogReady bool
	input        chan string
	results      chan trackLabelResult
	pending      map[string]bool
	cache        map[string]*list.Element
	recent       list.List
}

func newTrackLabels(done <-chan struct{}, read func(string) medialib.Track) *trackLabels {
	m := &trackLabels{
		input:   make(chan string, maxTrackLabelReads),
		results: make(chan trackLabelResult, maxTrackLabelReads),
		pending: make(map[string]bool),
		cache:   make(map[string]*list.Element),
	}
	go m.work(done, read)
	return m
}

func (m *trackLabels) work(done <-chan struct{}, read func(string) medialib.Track) {
	for {
		select {
		case <-done:
			return
		case path := <-m.input:
			select {
			case <-done:
				return
			default:
			}
			result := trackLabelResult{path, trackLabel(path, read(path))}
			select {
			case <-done:
				return
			case m.results <- result:
			}
		}
	}
}

func (m *trackLabels) useCatalog(index medialib.SearchIndex) {
	m.catalog, m.catalogReady = index, true
}

func (m *trackLabels) label(path string) string {
	if tags, ok := m.catalog.Lookup(path); ok {
		return trackLabel(path, tags)
	}
	if cached := m.cache[path]; cached != nil {
		m.recent.MoveToFront(cached)
		return cached.Value.(trackLabelResult).text
	}
	if m.catalogReady && !m.pending[path] && len(m.pending) < maxTrackLabelReads {
		m.pending[path] = true
		// At most maxTrackLabelReads pending (including the active read and
		// uncollected results), so the input channel always has room.
		m.input <- path
	}
	return filepath.Base(path)
}

// collect lets the playback UI tick refresh once for a batch of new labels.
func (m *trackLabels) collect() bool {
	changed := false
	for {
		select {
		case result := <-m.results:
			delete(m.pending, result.path)
			if el := m.recent.Back(); m.recent.Len() >= trackLabelCacheSize {
				delete(m.cache, el.Value.(trackLabelResult).path)
				m.recent.Remove(el)
			}
			m.cache[result.path] = m.recent.PushFront(result)
			// Refresh even for unchanged filenames, so visible rows that
			// couldn't be queued when full get a turn.
			changed = true
		default:
			return changed
		}
	}
}

func trackLabel(path string, tags medialib.Track) string {
	title := strings.TrimSpace(tags.Title)
	if title == "" {
		title = filepath.Base(path)
	}
	return joinContext(title, strings.TrimSpace(tags.Artist))
}
