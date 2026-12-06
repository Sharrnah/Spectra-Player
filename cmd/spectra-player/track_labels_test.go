package main

import (
	"container/list"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2/test"
)

func TestTrackLabelFallback(t *testing.T) {
	path := filepath.Join("music", "01.mp3")
	for _, c := range []struct {
		tags medialib.Track
		want string
	}{
		{medialib.Track{}, "01.mp3"},
		{medialib.Track{Title: " ", Artist: " Artist "}, "01.mp3 · Artist"},
		{medialib.Track{Title: " Song "}, "Song"},
		{medialib.Track{Title: "Song", Artist: "Artist", Album: "Not shown"}, "Song · Artist"},
	} {
		if got := trackLabel(path, c.tags); got != c.want {
			t.Errorf("label = %q, want %q", got, c.want)
		}
	}
}

func TestTrackLabelsLoadOnceOffUIAndPreferCatalog(t *testing.T) {
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	started := make(chan string, 2)
	release := make(chan struct{})
	m := newTrackLabels(done, func(path string) medialib.Track {
		started <- path
		<-release
		return medialib.Track{Title: "Audio tags", Artist: "Artist"}
	})
	if got := m.label("outside.flac"); got != "outside.flac" || len(m.pending) != 0 {
		t.Fatalf("read started before catalog was ready: %q, pending %v", got, m.pending)
	}
	m.useCatalog(medialib.NewSearchIndex([]medialib.Track{{Path: "indexed.flac", Title: "Catalog title"}}).Ordered(medialib.OrderTitle))
	if got := m.label("indexed.flac"); got != "Catalog title" || len(m.pending) != 0 {
		t.Fatalf("indexed path reread: %q, pending %v", got, m.pending)
	}
	if got := m.label("outside.flac"); got != "outside.flac" {
		t.Fatalf("fallback = %q", got)
	}
	select {
	case path := <-started:
		if path != "outside.flac" {
			t.Fatalf("read %q", path)
		}
	case <-time.After(time.Second):
		t.Fatal("metadata worker did not start")
	}
	defer close(release)
	m.label("outside.flac")
	if len(m.pending) != 1 || len(m.input) != 0 {
		t.Fatal("duplicate lookup while first read is pending")
	}
	// A scan completes while the outside lookup is still outstanding.
	m.useCatalog(medialib.NewSearchIndex([]medialib.Track{{Path: "outside.flac", Title: "New catalog title"}}))
	m.results <- trackLabelResult{"outside.flac", "Old tags"}
	if !m.collect() || m.label("outside.flac") != "New catalog title" {
		t.Fatal("late background result displaced catalog metadata")
	}
}

func TestTrackLabelsCollectMissingAndRetryAfterFull(t *testing.T) {
	m := &trackLabels{
		input:        make(chan string, maxTrackLabelReads),
		results:      make(chan trackLabelResult, maxTrackLabelReads),
		pending:      make(map[string]bool),
		cache:        make(map[string]*list.Element),
		catalogReady: true,
	}
	for i := range maxTrackLabelReads {
		m.label(fmt.Sprintf("%d.flac", i))
	}
	m.label("next.flac")
	if len(m.pending) != maxTrackLabelReads || m.pending["next.flac"] {
		t.Fatal("too many pending metadata reads")
	}
	path := <-m.input
	m.results <- trackLabelResult{path, path}
	if !m.collect() {
		t.Fatal("a completed untagged file must give other rows a turn")
	}
	m.label(path)
	m.label("next.flac")
	if m.pending[path] || !m.pending["next.flac"] {
		t.Fatal("untagged file not cached, or skipped next row")
	}
}

func TestQueueReuseClearsOldMetadata(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("queue")
	q := newTestQueue(w, a.Preferences(), player.New(), nil, nil, i18n.Localizer{})
	q.labels = &trackLabels{catalog: medialib.NewSearchIndex([]medialib.Track{{Path: "track1.flac", Title: "My Song", Artist: "My Band"}})}
	q.data.Append([]string{"track1.flac", "missing.flac"})
	row := newQueueRow(q)
	w.SetContent(row)
	row.bind(0)
	if got := row.name.Text; got != "My Song · My Band" {
		t.Fatalf("tagged row: %q", got)
	}
	row.bind(1)
	if got := row.name.Text; got != "missing.flac" {
		t.Fatalf("recycled row: %q", got)
	}
}
