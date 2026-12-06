package savedlists

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func TestPlaylistLifecycle(t *testing.T) {
	var l Library
	check := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("error %v; want %v", err, want)
		}
	}
	tracks := []string{"b.mp3", "a.mp3", "b.mp3"}
	check(l.Save("  Night   Drive ", tracks), nil)
	check(l.Save("Äther", nil), nil)
	check(l.Save("ambient", nil), nil)
	check(l.Save("night drive", nil), ErrExists)
	check(l.Save("äTHER", nil), ErrExists)
	check(l.Save(" \t ", nil), ErrInvalidName)
	check(l.Save("no\x00name", nil), ErrInvalidName)
	if got := l.Names(); !slices.Equal(got, []string{"ambient", "Night Drive", "Äther"}) {
		t.Fatalf("names: %q", got)
	}
	tracks[0] = "changed.mp3"
	got, ok := l.Tracks(" nIgHt drive ")
	want := []string{"b.mp3", "a.mp3", "b.mp3"}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("tracks: %q (%t)", got, ok)
	}
	got[1] = "changed.mp3"
	check(l.Rename("night drive", "ambient"), ErrExists)
	check(l.Rename("night drive", "NIGHT DRIVE"), nil)
	got, ok = l.Tracks("NIGHT DRIVE")
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("renamed tracks: %q (%t)", got, ok)
	}
	check(l.Replace("ambient", tracks), nil)
	tracks[0] = "again.mp3"
	got, ok = l.Tracks("ambient")
	if !ok || got[0] != "changed.mp3" {
		t.Fatalf("replaced tracks: %q (%t)", got, ok)
	}
	check(l.Remove(" NIGHT DRIVE "), nil)
	if _, ok := l.Tracks("night drive"); ok {
		t.Fatal("removed playlist still exists")
	}
	check(l.Remove("missing"), ErrNotFound)
	check(l.Rename("missing", "new"), ErrNotFound)
	check(l.Replace("missing", nil), ErrNotFound)
}

func TestJSONRoundTripAndAtomicFailures(t *testing.T) {
	var l Library
	if err := l.Save("Night Drive", []string{"G:\\Music\\track.mp3", "/home/user/track.flac"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Save("Empty", nil); err != nil {
		t.Fatal(err)
	}
	oldJSON, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var restored Library
	if err := json.Unmarshal(oldJSON, &restored); err != nil {
		t.Fatal(err)
	}
	newJSON, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	if string(newJSON) != string(oldJSON) {
		t.Fatalf("round trip: %s vs %s", oldJSON, newJSON)
	}
	for _, bad := range []string{
		`[{"name":"new"},{"name":"NEW"}]`,
		`[{"name":"okay"},{"name":""}]`,
		`[{"name":"oops","tracks":[false]}]`,
		`{"playlist":"invalid container"}`,
	} {
		if err := json.Unmarshal([]byte(bad), &restored); err == nil {
			t.Fatalf("accepted %s", bad)
		}
		after, err := json.Marshal(restored)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(oldJSON) {
			t.Fatalf("changed after invalid JSON: %s", after)
		}
	}
	if err := json.Unmarshal([]byte("[]"), &restored); err != nil {
		t.Fatal(err)
	}
	if len(restored.Names()) != 0 {
		t.Fatal("empty JSON list did not clear library")
	}
}

func TestAppendTrackPreservesOrderingAndSkipsExactDuplicates(t *testing.T) {
	var l Library
	if err := l.Save("Evening Mix", []string{"a.mp3", "b.mp3"}); err != nil {
		t.Fatal(err)
	}
	if added, err := l.AppendTrack(" evening  mix ", "c.mp3"); err != nil || !added {
		t.Fatalf("AppendTrack = %v, %v", added, err)
	}
	if added, err := l.AppendTrack("Evening Mix", "a.mp3"); err != nil || added {
		t.Fatalf("duplicate AppendTrack = %v, %v", added, err)
	}
	if added, err := l.AppendTrack("missing", "x.mp3"); err != ErrNotFound || added {
		t.Fatalf("missing AppendTrack = %v, %v", added, err)
	}
	tracks, _ := l.Tracks("Evening Mix")
	if !slices.Equal(tracks, []string{"a.mp3", "b.mp3", "c.mp3"}) {
		t.Fatalf("unexpected order: %v", tracks)
	}
}
