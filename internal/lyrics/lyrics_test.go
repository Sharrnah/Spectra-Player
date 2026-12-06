package lyrics

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTimeline(t *testing.T) {
	l := ParseLRC("\ufeff[ar:Artist]\r\n[00:04.25][00:14.25]Shared\r\n[00:02.500]<00:02.500>First\r\n[00:02.500]Übersetzung\r\n[00:19]\r\n[offset:+250]")
	if len(l.Lines) != 4 || l.Lines[0].Text != "First\nÜbersetzung" || l.Lines[0].At != 2250*time.Millisecond || l.Lines[1].At != 4*time.Second || l.Lines[3].Text != "" {
		t.Fatalf("%#v", l)
	}
	for pos, want := range map[int]int{0: -1, 2249: -1, 2250: 0, 3999: 0, 4000: 1, 14000: 2, 18750: 3, 20000: 3} {
		if got := l.IndexAt(time.Duration(pos) * time.Millisecond); got != want {
			t.Errorf("%d: %d != %d", pos, got, want)
		}
	}
	if l := ParseLRC("[00:05.1]x\n[offset:-250]"); l.Lines[0].At != 5350*time.Millisecond {
		t.Fatal(l)
	}
	if l := ParseLRC("  [ar:abc]\nA\n\n B"); l.Plain != "A\n\nB" {
		t.Fatal(l)
	}
}

func TestFindLocalLyrics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Test")
	save := func(ext string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path+ext, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(path + ".flac"); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	save(".TXT", []byte{0xff, 0xfe, 'H', 0, 'i', 0})
	save(".lrc", []byte{0xff})
	if l, err := Load(path + ".flac"); err != nil || l.Plain != "Hi" {
		t.Fatalf("%v %v", l, err)
	}
	save(".lrc", []byte("[00:01.00]Start"))
	if l, err := Load(path + ".flac"); err != nil || len(l.Lines) != 1 || l.Lines[0].Text != "Start" {
		t.Fatalf("%v %v", l, err)
	}
}
