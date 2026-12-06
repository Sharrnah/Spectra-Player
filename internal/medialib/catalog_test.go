package medialib

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestScanRootsAndSearch(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Archive")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	album := flacTag("TITLE=Velocity", "ArTiSt=Night Drive", "ALBUM=Pulse")
	write(filepath.Join(folder, "track.flac"), album)
	write(filepath.Join(folder, "cover.png"), []byte("not audio"))
	write(filepath.Join(root, "Zebra.MP3"), []byte("untagged"))
	mp3 := append(id3v24("TIT2", append([]byte{3}, []byte("Nächte")...)), make([]byte, 128)...)
	old := mp3[len(mp3)-128:]
	copy(old, "TAGOld title")
	copy(old[33:], "Night Drive")
	write(filepath.Join(root, "alpha.mp3"), mp3)

	flat, skipped, err := Scan([]Root{{Path: root}})
	if err != nil || skipped != 0 || len(flat) != 2 || flat[0].Title != "Nächte" || flat[0].Artist != "Night Drive" || flat[1].Title != "Zebra" {
		t.Fatalf("flat: %#v skipped %d err %v", flat, skipped, err)
	}

	tracks, skipped, err := Scan([]Root{{Path: folder}, {Path: root, Recursive: true}, {Path: filepath.Join(root, "missing")}})
	if !errors.Is(err, os.ErrNotExist) || skipped != 1 || len(tracks) != 3 {
		t.Fatalf("recursive: %#v skipped %d err %v", tracks, skipped, err)
	}
	got := Search(tracks, " NIGHT   archive Pulse ")
	if len(got) != 1 || got[0].Path != filepath.Join(folder, "track.flac") || got[0].Title != "Velocity" || got[0].Artist != "Night Drive" || got[0].Album != "Pulse" {
		t.Errorf("search: got %#v", got)
	}
	if got := Search(tracks, "  "); !reflect.DeepEqual(got, tracks) {
		t.Errorf("empty query changed tracks: %#v", got)
	}
	if got := Search(tracks, " NÄCHTE drive "); len(got) != 1 || got[0].Path != filepath.Join(root, "alpha.mp3") {
		t.Errorf("non-ASCII search: %#v", got)
	}
	if got := Search(tracks, " night nonexistent "); len(got) != 0 {
		t.Errorf("partial match: %#v", got)
	}
}

func TestScanCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, skipped, err := ScanContext(ctx, []Root{{Path: t.TempDir()}})
	if !errors.Is(err, context.Canceled) || len(got) > 0 || skipped > 0 {
		t.Fatalf("got %#v, %d, %v", got, skipped, err)
	}
}

func TestReadTags(t *testing.T) {
	tag := id3v24("TALB", []byte{1, 0xff, 0xfe, 0xc4, 0x00, 't', 0x00, 0x00, 0x00})
	if got := readTags(bytes.NewReader(tag), ".mp3"); got.Album != "Ät" {
		t.Errorf("UTF-16 album: %q", got.Album)
	}

	// ID3v2.3 integer frame size, Latin-1 text. A truncated
	// next frame must not discard the metadata already read.
	var tag3 = []byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 0}
	tag3 = append(tag3, 'T', 'P', 'E', '1', 0, 0, 0, 5, 0, 0, 0, 'J', 'o', 's', 0xe9)
	tag3 = append(tag3, 'T', 'A', 'L', 'B', 0, 0, 4, 0, 0, 0, 0)
	tag3[9] = byte(len(tag3) - 10)
	if got := readTags(bytes.NewReader(tag3), ".mp3"); got.Artist != "José" || got.Album != "" {
		t.Errorf("corrupt v2.3: %#v", got)
	}

	tag2 := []byte{'I', 'D', '3', 2, 0, 0, 0, 0, 0, 8, 'T', 'T', '2', 0, 0, 2, 0, 'X'}
	if got := readTags(bytes.NewReader(tag2), ".mp3"); got.Title != "X" {
		t.Errorf("v2.2 title: %q", got.Title)
	}
	if got := readTags(bytes.NewReader([]byte{'f', 'L', 'a', 'C', 0x84, 0x10, 0x00, 1, 1}), ".flac"); got != (Track{}) {
		t.Errorf("corrupt FLAC tags: %#v", got)
	}
}

func id3v24(name string, body []byte) []byte {
	// Fixtures fit in a one-byte syncsafe length.
	h := []byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, byte(10 + len(body))}
	f := append([]byte(name), 0, 0, 0, byte(len(body)), 0, 0)
	return append(append(h, f...), body...)
}

func flacTag(tags ...string) []byte {
	block := binary.LittleEndian.AppendUint32(nil, 0)
	block = binary.LittleEndian.AppendUint32(block, uint32(len(tags)))
	for _, tag := range tags {
		block = binary.LittleEndian.AppendUint32(block, uint32(len(tag)))
		block = append(block, tag...)
	}
	// Include a previous metadata block with two bogus artwork bytes.
	return append([]byte{'f', 'L', 'a', 'C', 6, 0, 0, 2, 0, 0, 0x84, 0, 0, byte(len(block))}, block...)
}

func TestRefreshReusesUnchangedAndReindexesChanged(t *testing.T) {
	root := t.TempDir()
	roots := []Root{{Path: root}}
	write := func(name, title string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, flacTag("TITLE="+title), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("a.flac", "Old")
	b := write("b.flac", "Same")
	d := write("d.flac", "Deleted")
	last, skipped, err := Scan(roots)
	if err != nil || skipped != 0 || len(last) != 3 {
		t.Fatalf("first scan: %v %d %v", last, skipped, err)
	}

	// The sentinel distinguishes cached metadata from reparsing the unchanged file.
	last[1].Title = "Cached"
	write(filepath.Base(a), "New")
	stamp := last[0].Modified.Add(3 * time.Second)
	if err := os.Chtimes(a, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	c := write("c.flac", "Added")
	if err := os.Remove(d); err != nil {
		t.Fatal(err)
	}

	got, skipped, err := RefreshContext(context.Background(), roots, last)
	if err != nil || skipped != 0 || len(got) != 3 || got[0].Title != "New" || got[1].Path != b || got[1].Title != "Cached" || got[2].Path != c || got[2].Title != "Added" {
		t.Fatalf("refresh: %v %d %v", got, skipped, err)
	}
}

func TestRefreshKeepsOfflineSourcesWithoutKeepingRemovedSources(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "online")
	offline := filepath.Join(root, "usb")
	detached := filepath.Join(root, "removed-from-library")
	for _, dir := range []string{live, offline, detached} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "title.flac"), flacTag("TITLE="+filepath.Base(dir)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	previous, skipped, err := Scan([]Root{{Path: live}, {Path: offline}, {Path: detached}})
	if err != nil || skipped != 0 || len(previous) != 3 {
		t.Fatalf("first scan: %v %d %v", previous, skipped, err)
	}
	temporary := filepath.Join(root, "offline")
	if err := os.Rename(offline, temporary); err != nil {
		t.Fatal(err)
	}
	roots := []Root{{Path: live}, {Path: offline}}
	got, skipped, err := RefreshContext(context.Background(), roots, previous)
	if !errors.Is(err, os.ErrNotExist) || skipped != 1 || len(got) != 2 || got[0].Source != live || got[1].Source != offline {
		t.Fatalf("offline refresh: %v %d %v", got, skipped, err)
	}
	if err := os.Rename(temporary, offline); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(offline, "title.flac")); err != nil {
		t.Fatal(err)
	}
	got, skipped, err = RefreshContext(context.Background(), roots, got)
	if err != nil || skipped != 0 || len(got) != 1 || got[0].Source != live {
		t.Fatalf("returned empty source: %v %d %v", got, skipped, err)
	}
}

func TestEmbeddedLyrics(t *testing.T) {
	dir := t.TempDir()
	mp3 := filepath.Join(dir, "example.mp3")
	tag := id3v24("USLT", append([]byte{3, 'd', 'e', 'u', 0}, []byte("Ärger\nZweite Zeile")...))
	if err := os.WriteFile(mp3, tag, 0600); err != nil {
		t.Fatal(err)
	}
	if got := EmbeddedLyrics(mp3); got != "Ärger\nZweite Zeile" {
		t.Fatal(got)
	}
	if got := id3Lyrics([]byte{1, 'e', 'n', 'g', 0xff, 0xfe, 0, 0, 'A', 0}); got != "A" {
		t.Fatal(got)
	}
	flac := filepath.Join(dir, "example.flac")
	data := flacTag("TITLE=Song", "LYRICS=Text", "SYNCEDLYRICS=[00:03]Text")
	if err := os.WriteFile(flac, data, 0600); err != nil {
		t.Fatal(err)
	}
	if got := EmbeddedLyrics(flac); got != "[00:03]Text" {
		t.Fatal(got)
	}
}
