package playlist

import (
	"slices"
	"testing"
)

func TestPreviousCandidatesInQueueOrder(t *testing.T) {
	q := New()
	q.Tracks = []string{"a", "missing", "c", "d"}
	for _, c := range []struct {
		index  int
		repeat Repeat
		want   []int
	}{
		{-1, All, nil}, {0, None, nil}, {0, All, []int{3, 2, 1}},
		{2, One, []int{1, 0}}, {2, All, []int{1, 0, 3}}, {3, None, []int{2, 1, 0}},
	} {
		q.Current, q.Repeat = c.index, c.repeat
		if got := q.PreviousCandidates(); !slices.Equal(got, c.want) || q.Current != c.index {
			t.Fatalf("index=%d repeat=%s candidates=%v want=%v", c.index, c.repeat, got, c.want)
		}
	}
	q.Tracks, q.Current, q.Repeat = []string{"one"}, 0, All
	if q.Previous() >= 0 || len(q.PreviousCandidates()) != 0 {
		t.Fatal("single track should not be its own previous candidate")
	}
}

func TestPreviousShuffleSkipsRepeatedHistoryAndCommitsOnlyOnSuccess(t *testing.T) {
	q := New()
	q.Tracks = []string{"a", "missing", "c", "untouched"}
	q.SetShuffle(true)
	// Actual order: a, missing, c, missing, c. Don't scan c as its own
	// predecessor, don't retry missing, and never enter untouched tracks.
	for _, index := range []int{0, 1, 2, 1, 2} {
		q.Activate(index, false)
	}
	history, bag := slices.Clone(q.history), slices.Clone(q.bag)
	if got := q.PreviousCandidates(); !slices.Equal(got, []int{1, 0}) ||
		!slices.Equal(q.history, history) || !slices.Equal(q.bag, bag) || q.Current != 2 {
		t.Fatalf("non-mutating history candidates: %v, history %v, bag %v", got, q.history, q.bag)
	}
	q.Activate(0, true)
	if q.Current != 0 || q.Previous() >= 0 || q.Next(false) != 2 {
		t.Fatalf("backtracking past failed entries: current=%d history=%v bag=%v", q.Current, q.history, q.bag)
	}
}

func TestPreviousShuffleUsesMostRecentMatchingOccurrence(t *testing.T) {
	q := New()
	q.Tracks = []string{"a", "b", "c", "missing", "e"}
	q.SetShuffle(true)
	for _, index := range []int{0, 1, 2, 1, 3, 4} {
		q.Activate(index, false)
	}
	q.Activate(1, true)
	if !slices.Equal(q.history, []int{0, 1, 2}) || q.Previous() != 2 || q.Next(false) != 4 {
		t.Fatalf("backtracking to the most recent b: history=%v bag=%v", q.history, q.bag)
	}
}
