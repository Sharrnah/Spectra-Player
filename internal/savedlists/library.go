package savedlists

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

var (
	ErrInvalidName = errors.New("invalid playlist name")
	ErrExists      = errors.New("playlist already exists")
	ErrNotFound    = errors.New("playlist not found")
)

type entry struct {
	Name   string   `json:"name"`
	Tracks []string `json:"tracks"`
}

// Library holds named playlists. Its zero value is an empty library.
// Like a map, a Library should not be mutated concurrently.
type Library struct{ entries []entry }

func normalize(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidName
	}
	return name, nil
}

func (l Library) index(name string) int {
	return slices.IndexFunc(l.entries, func(item entry) bool {
		return strings.EqualFold(name, item.Name)
	})
}

// Names returns playlist names sorted case-insensitively.
func (l Library) Names() []string {
	names := make([]string, 0, len(l.entries))
	for _, item := range l.entries {
		names = append(names, item.Name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return names
}

// Tracks returns an independent copy of the ordering in a playlist.
func (l Library) Tracks(name string) ([]string, bool) {
	name, err := normalize(name)
	if err != nil {
		return nil, false
	}
	i := l.index(name)
	if i < 0 {
		return nil, false
	}
	return slices.Clone(l.entries[i].Tracks), true
}

// Save creates a playlist without overwriting an existing one.
func (l *Library) Save(name string, tracks []string) error {
	name, err := normalize(name)
	if err != nil {
		return err
	}
	if l.index(name) >= 0 {
		return ErrExists
	}
	l.entries = append(l.entries, entry{Name: name, Tracks: append([]string{}, tracks...)})
	return nil
}

// Replace changes a playlist's tracks without changing its name.
func (l *Library) Replace(name string, tracks []string) error {
	name, err := normalize(name)
	if err != nil {
		return err
	}
	i := l.index(name)
	if i < 0 {
		return ErrNotFound
	}
	l.entries[i].Tracks = append([]string{}, tracks...)
	return nil
}

// AppendTrack adds a nonempty path to the end of an existing playlist.
// It reports whether the path was added; an exact duplicate is a no-op.
func (l *Library) AppendTrack(name, path string) (bool, error) {
	added, err := l.AppendTracks(name, []string{path})
	return added > 0, err
}

// AppendTracks adds non-empty paths not already in the playlist, in input order.
func (l *Library) AppendTracks(name string, paths []string) (int, error) {
	name, err := normalize(name)
	if err != nil {
		return 0, err
	}
	i := l.index(name)
	if i < 0 {
		return 0, ErrNotFound
	}

	tracks := l.entries[i].Tracks
	seen := make(map[string]bool, len(tracks)+len(paths))
	for _, path := range tracks {
		seen[path] = true
	}
	before := len(tracks)
	for _, path := range paths {
		if path != "" && !seen[path] {
			tracks = append(tracks, path)
			seen[path] = true
		}
	}
	l.entries[i].Tracks = tracks
	return len(tracks) - before, nil
}

// Rename changes a playlist's name, preserving its tracks.
func (l *Library) Rename(oldName, newName string) error {
	oldName, err := normalize(oldName)
	if err != nil {
		return err
	}
	newName, err = normalize(newName)
	if err != nil {
		return err
	}
	i := l.index(oldName)
	if i < 0 {
		return ErrNotFound
	}
	if j := l.index(newName); j >= 0 && j != i {
		return ErrExists
	}
	l.entries[i].Name = newName
	return nil
}

// Remove deletes a playlist without touching the music files it references.
func (l *Library) Remove(name string) error {
	name, err := normalize(name)
	if err != nil {
		return err
	}
	i := l.index(name)
	if i < 0 {
		return ErrNotFound
	}
	l.entries = slices.Delete(l.entries, i, i+1)
	return nil
}

func (l Library) MarshalJSON() ([]byte, error) {
	return json.Marshal(append([]entry{}, l.entries...))
}

func (l *Library) UnmarshalJSON(data []byte) error {
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	var next Library
	for i, item := range entries {
		if err := next.Save(item.Name, item.Tracks); err != nil {
			return fmt.Errorf("playlist %d: %w", i+1, err)
		}
	}
	*l = next
	return nil
}
