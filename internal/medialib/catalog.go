// Package medialib builds a local catalog of playable audio files.
package medialib

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"example.local/spectra-player/internal/playlist"
)

type Root struct {
	Path      string
	Recursive bool
}

type Track struct {
	Path, Title, Artist, Album string
	Modified                   time.Time
	Bytes                      int64
	Source                     string `json:",omitempty"`
}

type Catalog struct {
	Roots  []Root
	Tracks []Track
}

func Scan(roots []Root) ([]Track, int, error) {
	return ScanContext(context.Background(), roots)
}

// ScanContext returns successfully scanned tracks even if a different root cannot
// be read. Skipped counts inaccessible roots, directories and files, not duplicates
// or tracks without metadata. Cancellation is checked between roots and tracks.
func ScanContext(ctx context.Context, roots []Root) ([]Track, int, error) {
	return RefreshContext(ctx, roots, nil)
}

// RefreshContext verifies every path but only parses tags of new or modified files.
func RefreshContext(ctx context.Context, roots []Root, previous []Track) (tracks []Track, skipped int, err error) {
	cached := make(map[string]Track, len(previous))
	for _, track := range previous {
		cached[pathKey(track.Path)] = track
	}
	seen := make(map[string]bool)
	var unavailable []Root
	for _, root := range roots {
		if ctx.Err() != nil {
			return tracks, skipped, errors.Join(err, ctx.Err())
		}
		if info, e := os.Stat(root.Path); e != nil || !info.IsDir() {
			if e == nil {
				e = errors.New("not a folder")
			}
			skipped++
			err = errors.Join(err, fmt.Errorf("%s: %w", root.Path, e))
			unavailable = append(unavailable, root)
			continue
		}
		paths, count, e := playlist.FolderContext(ctx, root.Path, root.Recursive)
		if ctx.Err() != nil {
			return nil, skipped, errors.Join(err, ctx.Err())
		}
		skipped += count
		if e != nil {
			skipped++
			err = errors.Join(err, fmt.Errorf("%s: %w", root.Path, e))
			unavailable = append(unavailable, root)
		}
		for _, path := range paths {
			if ctx.Err() != nil {
				return tracks, skipped, errors.Join(err, ctx.Err())
			}
			key := pathKey(path)
			if seen[key] {
				continue
			}
			seen[key] = true
			info, e := os.Stat(path)
			if e != nil || !info.Mode().IsRegular() {
				skipped++
				continue
			}
			if track, ok := cached[key]; ok && track.Bytes == info.Size() && track.Modified.Equal(info.ModTime()) {
				track.Path, track.Source = path, root.Path
				tracks = append(tracks, track)
				continue
			}
			file, e := os.Open(path)
			if e != nil {
				skipped++
				continue
			}
			info, e = file.Stat()
			if e != nil || !info.Mode().IsRegular() {
				file.Close()
				skipped++
				continue
			}
			t := readTags(file, strings.ToLower(filepath.Ext(path)))
			file.Close()
			t.Path, t.Bytes, t.Modified, t.Source = path, info.Size(), info.ModTime(), root.Path
			if t.Title == "" {
				base := filepath.Base(path)
				t.Title = strings.TrimSuffix(base, filepath.Ext(base))
				if t.Title == "" {
					t.Title = base
				}
			}
			tracks = append(tracks, t)
		}
	}
	for _, track := range previous {
		key := pathKey(track.Path)
		if seen[key] {
			continue
		}
		for _, root := range unavailable {
			if belongsTo(track, root) {
				tracks = append(tracks, track)
				seen[key] = true
				break
			}
		}
	}
	sort.Slice(tracks, func(i, j int) bool {
		a, b := strings.ToLower(tracks[i].Path), strings.ToLower(tracks[j].Path)
		if a == b {
			return tracks[i].Path < tracks[j].Path
		}
		return a < b
	})
	return tracks, skipped, err
}

func belongsTo(track Track, root Root) bool {
	// Source identifies even a root chosen through a symbolic link. Older
	// catalog records have no source, so recover straightforward path matches.
	if track.Source != "" {
		return pathKey(track.Source) == pathKey(root.Path)
	}
	rel, err := filepath.Rel(pathKey(root.Path), pathKey(track.Path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return root.Recursive || filepath.Dir(rel) == "."
}

func pathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// Search preserves the input ordering; every space-separated query term must
// match a title, artist, album, or path. Use SearchIndex for repeated queries.
func Search(tracks []Track, query string) []Track {
	return search(tracks, nil, nil, query)
}

type SearchIndex struct {
	tracks []Track
	keys   []string
	order  []int
	byPath map[string]int
}

// NewSearchIndex caches normalized keys for an immutable catalog snapshot.
// Replace the index when the catalog changes.
func NewSearchIndex(tracks []Track) SearchIndex {
	index := SearchIndex{tracks: tracks, keys: make([]string, len(tracks)), byPath: make(map[string]int, len(tracks))}
	for i, track := range tracks {
		index.keys[i] = searchKey(track)
		index.byPath[pathKey(track.Path)] = i
	}
	return index
}

// Lookup returns catalog metadata by path, independently of search or sort.
func (idx SearchIndex) Lookup(path string) (Track, bool) {
	i, ok := idx.byPath[pathKey(path)]
	if !ok {
		return Track{}, false
	}
	return idx.tracks[i], true
}

func (idx SearchIndex) Search(query string) []Track {
	return search(idx.tracks, idx.keys, idx.order, query)
}

func searchKey(track Track) string {
	return strings.ToLower(strings.Join([]string{track.Title, track.Artist, track.Album, track.Path}, "\n"))
}

func search(tracks []Track, keys []string, order []int, query string) []Track {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 && order == nil {
		return tracks
	}
	var matches []Track
	if len(words) == 0 {
		matches = make([]Track, 0, len(tracks))
	}
	for i := range tracks {
		if order != nil {
			i = order[i]
		}
		track := tracks[i]
		var fields string
		if keys != nil {
			fields = keys[i]
		} else {
			fields = searchKey(track)
		}
		match := true
		for _, word := range words {
			if !strings.Contains(fields, word) {
				match = false
				break
			}
		}
		if match {
			matches = append(matches, track)
		}
	}
	return matches
}
