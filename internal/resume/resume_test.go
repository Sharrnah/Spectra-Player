package resume

import "testing"

func TestBookmark(t *testing.T) {
	b := Capture("/music/song.wav", 9.5, 120, false)
	if b.At("/music/song.wav") != 9.5 || b.At("/other/song.wav") != 0 {
		t.Fatal(b)
	}
	for _, b := range []Bookmark{
		Capture("/music/song.wav", 0, 120, false),
		Capture("/music/song.wav", 119, 120, false),
		Capture("/music/song.wav", 9, 0, false),
		Capture("/music/song.wav", 9, 120, true),
		Decode(`{"path":"a","seconds":1e999}`),
		Decode(`{"path":"a","seconds":-4}`),
	} {
		if b != (Bookmark{}) {
			t.Fatalf("unusable bookmark: %+v", b)
		}
	}
	if got := Decode(`{"path":"/music/song.wav","seconds":9.5}`); got != b {
		t.Fatal(got)
	}
}
