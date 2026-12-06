package medialib

import (
	"fmt"
	"reflect"
	"testing"
)

func TestSearchIndexMatchesCatalogSemantics(t *testing.T) {
	tracks := []Track{
		{Title: "Nächte", Artist: "LUNA", Album: "Stadt", Path: "/A/first.mp3"},
		{Title: "NACHT", Artist: "Luna", Album: "Morgen", Path: "/B/second.flac"},
		{Title: "Puls", Artist: "Nacht", Path: "/A/third.wav"},
	}
	index := NewSearchIndex(tracks)
	for _, q := range []string{"", "  NÄCHTE Luna  ", "/a/ nacht", "luna stadt", "Puls", "absent"} {
		if got, want := index.Search(q), Search(tracks, q); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: %v != %v", q, got, want)
		}
	}
}

func BenchmarkSearch100k(b *testing.B) {
	tracks := make([]Track, 100000)
	for i := range tracks {
		tracks[i] = Track{Title: fmt.Sprintf("Nachtfahrt %06d", i), Artist: "Luna Nord", Album: "Skyline", Path: fmt.Sprintf("/media/Musik/Skyline/Track_%06d.flac", i)}
	}
	index := NewSearchIndex(tracks)
	const query = "luna 99999"
	b.Run("recompute", func(b *testing.B) {
		for b.Loop() {
			Search(tracks, query)
		}
	})
	b.Run("indexed", func(b *testing.B) {
		for b.Loop() {
			index.Search(query)
		}
	})
}

func TestSearchIndexOrdering(t *testing.T) {
	tracks := []Track{
		{Title: "Zebra", Artist: "Beta", Album: "Album A", Path: "/A"},
		{Title: "Apfel", Artist: "Beta", Album: "Album B", Path: "/B"},
		{Title: "Birne", Artist: "Alpha", Album: "Album C", Path: "/C"},
		{Title: "Birne", Path: "/D"},
	}
	base := NewSearchIndex(tracks)
	index := base.Ordered(OrderArtist)
	got := index.Search("")
	want := []Track{tracks[2], tracks[1], tracks[0], tracks[3]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := index.Search("beta"); !reflect.DeepEqual(got, want[1:3]) {
		t.Fatal(got)
	}
	if got := index.Ordered(OrderPath).Search(""); !reflect.DeepEqual(got, tracks) {
		t.Fatal(got)
	}
}
