package playlist

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func fakeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestFolderDepthAndFiltering(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "A.MP3")
	b := filepath.Join(root, "Mix", "b.flac")
	c := filepath.Join(root, "Mix", "Deep", "c.ogg")
	for _, p := range []string{a, b, c, filepath.Join(root, "cover.jpg"), filepath.Join(root, "unused.m3u8")} {
		fakeFile(t, p)
	}
	_ = os.Symlink(root, filepath.Join(root, "Mix", "loop"))
	flat, _, err := Folder(root, false)
	if err != nil || !reflect.DeepEqual(flat, []string{a}) {
		t.Fatalf("flat: %v %v", flat, err)
	}
	full, _, err := Folder(root, true)
	if err != nil || !reflect.DeepEqual(full, []string{a, b, c}) {
		t.Fatalf("recursive: %v %v", full, err)
	}
}

func TestM3URoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "# Grün.mp3")
	b := filepath.Join(dir, "Sub", "Other.flac")
	fakeFile(t, a)
	fakeFile(t, b)
	var exported bytes.Buffer
	if err := WriteM3U(&exported, dir, []string{b, a}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(exported.String(), "./# Grün.mp3") {
		t.Fatalf("hash-prefixed filename must escape comment syntax: %s", &exported)
	}
	raw := "\uFEFF" + exported.String() + "#EXTINF:12,ignored\r\nhttps://example.com/song.mp3\r\nmissing.mp3\r\n"
	got, skipped, err := ReadM3U(strings.NewReader(raw), dir)
	if err != nil || skipped != 2 || !reflect.DeepEqual(got, []string{b, a}) {
		t.Fatalf("got %v, %d skipped, %v", got, skipped, err)
	}
}

func TestQueueRepeatAndEdits(t *testing.T) {
	q := New()
	if q.Append([]string{"a.mp3", "b.mp3", "c.mp3", "b.mp3"}) != 3 {
		t.Fatal("deduplication failed")
	}
	q.Activate(1, false)
	if q.Next(true) != 2 || q.Previous() != 0 {
		t.Fatal("transport")
	}
	q.Repeat = One
	if q.Next(true) != 1 || q.Next(false) != 2 {
		t.Fatal("repeat-one must only affect auto advance")
	}
	q.Move(1, 2)
	if q.Current != 2 || q.Tracks[q.Current] != "b.mp3" {
		t.Fatal("moving active track")
	}
	q.Repeat = All
	if q.Next(true) != 0 {
		t.Fatal("repeat-all did not wrap")
	}
	q.Remove(0)
	if q.Current != 1 || q.Tracks[q.Current] != "b.mp3" {
		t.Fatal("removal must preserve active index")
	}
}

func TestShuffleCycleAndHistory(t *testing.T) {
	q := New()
	q.Append([]string{"a.mp3", "b.mp3", "c.mp3", "d.mp3"})
	q.SetShuffle(true)
	seen := map[int]bool{}
	for range q.Tracks {
		index := q.Next(true)
		if index < 0 || seen[index] {
			t.Fatalf("repeated or missing %d", index)
		}
		seen[index] = true
		q.Activate(index, false)
	}
	if q.Next(true) != -1 {
		t.Fatal("shuffle without repeat shouldn't restart")
	}
	previous := q.Previous()
	if previous < 0 || previous == q.Current {
		t.Fatal("cannot return to previously played track")
	}
	old := q.Current
	q.Activate(previous, true)
	if q.Next(false) != old {
		t.Fatal("forward must revisit track after back")
	}
}

func TestCandidatesHaveFiniteOrder(t *testing.T) {
	q := New()
	q.Append([]string{"good.mp3", "missing.mp3", "another-good.mp3"})
	q.Activate(0, false)
	if got := q.Candidates(true); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatal(got)
	}
	q.Repeat = One
	if got := q.Candidates(true); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatal(got)
	}
	q.Repeat = All
	if got := q.Candidates(false); !reflect.DeepEqual(got, []int{1, 2, 0}) {
		t.Fatal(got)
	}
	q.SetShuffle(true)
	seen := map[int]bool{}
	for _, i := range q.Candidates(true) {
		if seen[i] {
			t.Fatal("duplicate candidate", i)
		}
		seen[i] = true
	}
	if len(seen) != 3 || q.Current != 0 {
		t.Fatal("shuffle candidate selection is incomplete or changes active track", seen)
	}
}

func TestInsertAfterCurrentPreservesOccurrencesAndShuffleHistory(t *testing.T) {
	q := New()
	q.Append([]string{"one.mp3", "two.mp3", "three.mp3", "four.mp3"})
	q.SetShuffle(true)
	q.Activate(3, false)
	q.Activate(1, false)
	q.Activate(0, false)
	start, added := q.InsertAfterCurrent([]string{"two.mp3", "dropped.mp3", "./dropped.mp3"})
	want := []string{"one.mp3", "two.mp3", "dropped.mp3", "two.mp3", "three.mp3", "four.mp3"}
	if start != 1 || added != 2 || q.Current != 0 || !slices.Equal(q.Tracks, want) {
		t.Fatalf("start %d added %d current %d tracks %q", start, added, q.Current, q.Tracks)
	}
	if got := q.PreviousCandidates(); !slices.Equal(got, []int{3, 5}) {
		t.Fatalf("history changed: %v", got)
	}
}
