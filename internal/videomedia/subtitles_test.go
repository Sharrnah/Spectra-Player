package videomedia

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubRipTimeline(t *testing.T) {
	subs, err := parseSubRip("\ufeff2\r\n00:00:02,000 --> 00:00:04,250\r\n<i>Second</i>\r\n\r\n1\r\n00:00:01,200 --> 00:00:03,000 X1:0\r\n{\\an7}<b>First</b><br>next &amp; final\r\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		sec  float64
		want string
	}{
		{-1, ""},
		{math.NaN(), ""},
		{1.199, ""},
		{1.200, "First\nnext & final"},
		{2, "First\nnext & final\nSecond"},
		{3, "Second"},
		{4.250, ""},
		{1.200, "First\nnext & final"}, // backward seek
	} {
		if got := subs.At(tt.sec); got != tt.want {
			t.Errorf("at %.3f: %q, want %q", tt.sec, got, tt.want)
		}
	}
}

func TestSubtitleSidecarAndUnsupportedStream(t *testing.T) {
	base := filepath.Join(t.TempDir(), "local movie")
	source := &Source{path: base + ".mkv"}
	if options := source.SubtitleOptions(); len(options) != 0 {
		t.Fatal(options)
	}
	path := base + ".SRT"
	if err := os.WriteFile(path, []byte("1\n00:00:00,000 --> 00:00:01,000\nOnly an external subtitle.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	options := source.SubtitleOptions()
	if len(options) != 1 || options[0].Index != SidecarSubtitleIndex || !options[0].Supported {
		t.Fatal(options)
	}
	cues, err := source.LoadSubtitles(context.Background(), options[0].Index)
	if err != nil || cues.At(0.5) != "Only an external subtitle." {
		t.Fatalf("%q: %v", cues.At(0.5), err)
	}
	if _, err := source.LoadSubtitles(context.Background(), 77); !errors.Is(err, errSubtitleTrack) {
		t.Fatal(err)
	}
	if supportedSubtitle("hdmv_pgs_subtitle") || supportedSubtitle("dvd_subtitle") {
		t.Fatal("bitmap subtitles cannot be displayed as plain text")
	}
}

func TestSubRipRejectsInvalidOrOversizedInput(t *testing.T) {
	for _, raw := range []string{"", "\xffBad UTF-8", "00:60:00,000 --> 00:60:01,000\nInvalid timestamp", strings.Repeat("x", maxSubtitleSize+1)} {
		if _, err := readSubtitles(strings.NewReader(raw)); !errors.Is(err, errInvalidSubtitles) {
			t.Fatal(err)
		}
	}
}
