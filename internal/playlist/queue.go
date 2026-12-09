package playlist

import (
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type Repeat string

const (
	None Repeat = "Aus"
	All  Repeat = "Alle"
	One  Repeat = "Titel"
)

type Queue struct {
	Tracks  []string `json:"tracks"`
	Current int      `json:"current"`
	Shuffle bool     `json:"shuffle"`
	Repeat  Repeat   `json:"repeat"`
	bag     []int
	history []int
}

func New() Queue { return Queue{Current: -1, Repeat: None} }

func (q *Queue) Validate() {
	if q.Current < 0 || q.Current >= len(q.Tracks) {
		q.Current = -1
	}
	if q.Repeat != All && q.Repeat != One {
		q.Repeat = None
	}
}

func key(path string) string {
	p := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

func (q *Queue) Append(paths []string) int {
	existing := make(map[string]bool, len(q.Tracks)+len(paths))
	for _, path := range q.Tracks {
		existing[key(path)] = true
	}
	start := len(q.Tracks)
	for _, path := range paths {
		k := key(path)
		if !existing[k] {
			q.Tracks = append(q.Tracks, path)
			existing[k] = true
		}
	}
	if len(q.Tracks) > start {
		q.bag = nil
	}
	return len(q.Tracks) - start
}

// InsertAfterCurrent inserts an explicitly requested batch before the upcoming
// queue. Existing occurrences stay put relative to each other; even if a path
// is already queued elsewhere, an explicit drop is a new play request.
func (q *Queue) InsertAfterCurrent(paths []string) (start, added int) {
	start = min(max(q.Current+1, 0), len(q.Tracks))
	seen := make(map[string]bool, len(paths))
	tracks := make([]string, 0, len(paths))
	for _, path := range paths {
		k := key(path)
		if !seen[k] {
			tracks = append(tracks, path)
			seen[k] = true
		}
	}
	added = len(tracks)
	if added == 0 {
		return
	}
	q.Tracks = slices.Insert(q.Tracks, start, tracks...)
	for i, index := range q.history {
		if index >= start {
			q.history[i] += added
		}
	}
	q.bag = nil
	return
}

func (q *Queue) SetShuffle(value bool) { q.Shuffle = value; q.bag = nil; q.history = nil }

func (q *Queue) Remove(index int) { q.RemoveMany([]int{index}) }

// RemoveMany removes row occurrences atomically and updates the current index
// once. Invalid indices and duplicates do not affect the resulting queue.
func (q *Queue) RemoveMany(indices []int) bool {
	remove := make(map[int]bool, len(indices))
	for _, i := range indices {
		if i >= 0 && i < len(q.Tracks) {
			remove[i] = true
		}
	}
	if len(remove) == 0 {
		return false
	}
	tracks := q.Tracks[:0]
	current := -1
	for i, track := range q.Tracks {
		if remove[i] {
			continue
		}
		if i == q.Current {
			current = len(tracks)
		}
		tracks = append(tracks, track)
	}
	clear(q.Tracks[len(tracks):])
	q.Tracks, q.Current = tracks, current
	q.bag, q.history = nil, nil
	return true
}

func (q *Queue) Move(from, to int) bool {
	if from < 0 || to < 0 || from >= len(q.Tracks) || to >= len(q.Tracks) || from == to {
		return false
	}
	track := q.Tracks[from]
	if from < to {
		copy(q.Tracks[from:to], q.Tracks[from+1:to+1])
	} else {
		copy(q.Tracks[to+1:from+1], q.Tracks[to:from])
	}
	q.Tracks[to] = track
	switch {
	case q.Current == from:
		q.Current = to
	case from < q.Current && q.Current <= to:
		q.Current--
	case to <= q.Current && q.Current < from:
		q.Current++
	}
	q.bag, q.history = nil, nil
	return true
}

func (q *Queue) rebuildBag() {
	q.bag = make([]int, 0, len(q.Tracks))
	for _, i := range rand.Perm(len(q.Tracks)) {
		if i != q.Current {
			q.bag = append(q.bag, i)
		}
	}
}

// Candidates returns a finite, duplicate-free order so playback can skip
// unavailable songs without advancing the current index before a load succeeds.
func (q *Queue) Candidates(automatic bool) []int {
	size := len(q.Tracks)
	if size == 0 {
		return nil
	}
	var result []int
	seen := make(map[int]bool, size)
	add := func(index int) {
		if index >= 0 && index < size && !seen[index] {
			seen[index] = true
			result = append(result, index)
		}
	}
	if automatic && q.Repeat == One {
		add(q.Current)
	}
	if q.Shuffle {
		if q.bag == nil || (len(q.bag) == 0 && q.Repeat == All) {
			q.rebuildBag()
		}
		for _, index := range q.bag {
			add(index)
		}
		if q.Repeat == All {
			// A damaged file at the end of one cycle must not block a healthy
			// track outside that cycle. Only include each index once.
			for _, index := range rand.Perm(size) {
				if index != q.Current {
					add(index)
				}
			}
			add(q.Current)
		}
		return result
	}
	for index := q.Current + 1; index < size; index++ {
		add(index)
	}
	if q.Repeat == All {
		for index := 0; index <= q.Current; index++ {
			add(index)
		}
	}
	return result
}

func (q *Queue) Next(automatic bool) int {
	result := q.Candidates(automatic)
	if len(result) == 0 {
		return -1
	}
	return result[0]
}

func (q *Queue) Previous() int {
	if q.Shuffle {
		if len(q.history) == 0 {
			return -1
		}
		return q.history[len(q.history)-1]
	}
	if q.Current > 0 {
		return q.Current - 1
	}
	if q.Current == 0 && q.Repeat == All && len(q.Tracks) > 1 {
		return len(q.Tracks) - 1
	}
	return -1
}

// PreviousCandidates returns the older tracks without changing playback or
// consuming shuffle history. A failed candidate is attempted only once.
func (q *Queue) PreviousCandidates() []int {
	if q.Previous() < 0 {
		return nil
	}
	var candidates []int
	if q.Shuffle {
		seen := map[int]bool{q.Current: true}
		for i := len(q.history) - 1; i >= 0; i-- {
			index := q.history[i]
			if !seen[index] {
				seen[index] = true
				candidates = append(candidates, index)
			}
		}
		return candidates
	}
	for i := q.Current - 1; i >= 0; i-- {
		candidates = append(candidates, i)
	}
	if q.Repeat == All {
		for i := len(q.Tracks) - 1; i > q.Current; i-- {
			candidates = append(candidates, i)
		}
	}
	return candidates
}

func (q *Queue) historyIndex(index int) int {
	for i := len(q.history) - 1; i >= 0; i-- {
		if q.history[i] == index {
			return i
		}
	}
	return -1
}

func (q *Queue) Activate(index int, back bool) {
	if index < 0 || index >= len(q.Tracks) {
		return
	}
	if q.Shuffle {
		if q.bag == nil {
			q.rebuildBag()
		}
		if q.Current >= 0 && index != q.Current {
			restore := -1
			if back {
				restore = q.historyIndex(index)
			}
			if restore >= 0 {
				q.history = q.history[:restore]
				q.bag = append([]int{q.Current}, q.bag...)
			} else {
				q.history = append(q.history, q.Current)
				if len(q.history) > len(q.Tracks)*2 {
					q.history = q.history[1:]
				}
			}
		}
		for i, candidate := range q.bag {
			if candidate == index {
				q.bag = append(q.bag[:i], q.bag[i+1:]...)
				break
			}
		}
	}
	q.Current = index
}

// CanAdvance reports whether the manual Next action has any candidates
// without rebuilding a shuffled queue or allocating the candidate list.
func (q *Queue) CanAdvance() bool {
	size := len(q.Tracks)
	if size == 0 {
		return false
	}
	if q.Repeat == All {
		return true
	}
	if q.Shuffle {
		if q.bag == nil {
			return size > 1 || q.Current < 0
		}
		return len(q.bag) > 0
	}
	return q.Current+1 < size
}
