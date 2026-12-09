package main

import (
	"image"
	"os"
	"testing"
	"time"

	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2/test"
)

func TestVideoTrackLabel(t *testing.T) {
	for _, tt := range []struct{ title, lang, want string }{
		{"", "eng", "English"},
		{"Dialog", "deu", "Dialog · Deutsch"},
		{"  English  ", "eng", "English"},
		{"", "und", "Track 1"},
		{"", "mangled-metadata-invalid", "Track 1"},
	} {
		if got := videoTrackLabel(tt.title, tt.lang, "Track 1"); got != tt.want {
			t.Errorf("%q, %q: %q, want %q", tt.title, tt.lang, got, tt.want)
		}
	}
}

func TestVideoSubtitlesFixture(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_SUBTITLE_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_SUBTITLE_VIDEO to use the real bundled decoder")
	}
	source, err := videomedia.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	a := test.NewApp()
	t.Cleanup(a.Quit)
	tr := func(s string) string { return s }
	out := newVisualOutput(a, tr)
	out.openWindow()
	t.Cleanup(out.closeWindow)
	out.showFrame(image.NewRGBA(image.Rect(0, 0, 64, 48)))
	out.showLyrics("lyrics remain separate", "next lyric")
	failure := make(chan error, 1)
	v := newVideoSubtitles(out, func(err error) { failure <- err })
	t.Cleanup(v.stop)
	calls := make(chan func(), 4)
	v.dispatch = func(fn func()) { calls <- fn }

	v.update(nil, false, 0)
	if v.menuItem(tr) != nil {
		t.Fatal("audio-only playback must not show subtitle controls")
	}
	out.resetVideoModes(true)
	out.presentVideoFrame(&videomedia.Frame{Image: image.NewRGBA(image.Rect(0, 0, 64, 48))})
	v.update(source, true, 0)
	item := v.menuItem(tr)
	if item == nil || len(item.ChildMenu.Items) != 3 || !item.ChildMenu.Items[0].Checked {
		t.Fatalf("embedded options: %#v", item)
	}
	english, german := item.ChildMenu.Items[1], item.ChildMenu.Items[2]
	if english.Label != "English" || german.Label != "Deutsch" || english.Disabled || german.Disabled {
		t.Fatalf("labels: %q, %q", english.Label, german.Label)
	}

	wait := func() func() {
		t.Helper()
		select {
		case callback := <-calls:
			return callback
		case <-time.After(5 * time.Second):
			t.Fatal("subtitle decode timed out")
			return nil
		}
	}
	german.Action()
	germanReady := wait()
	english.Action()
	germanReady() // stale callback must not change the active selection
	if out.main.subtitle.label.Text != "" {
		t.Fatal("expired selection painted a frame")
	}
	wait()()
	select {
	case err := <-failure:
		t.Fatal(err)
	default:
	}
	assertText := func(text string) {
		t.Helper()
		if out.main.subtitle.label.Text != text || out.extra.subtitle.label.Text != text {
			t.Fatalf("mismatched subtitles: %q / %q, expected %q", out.main.subtitle.label.Text, out.extra.subtitle.label.Text, text)
		}
	}
	v.update(source, true, 0.9)
	assertText("Hello test viewer.")
	if out.main.caption.wrapper.Visible() {
		t.Fatal("lyrics showing behind subtitles")
	}
	v.update(source, true, 1.5)
	assertText("") // a cue ends before the next one starts
	v.update(source, true, 2.5)
	assertText("Goodbye.")
	v.update(source, true, .9)
	assertText("Hello test viewer.") // seeking backward
	out.setVideoMode(mainPicture, false)
	v.update(source, true, .9)
	if out.main.subtitle.label.Text != "" || out.main.caption.label.Text != "lyrics remain separate" ||
		out.extra.subtitle.label.Text != "Hello test viewer." || out.extra.caption.wrapper.Visible() {
		t.Fatal("subtitles and shader lyrics must stay in their respective windows")
	}
	out.setVideoMode(detachedPicture, false)
	v.update(source, false, .9)
	assertText("")
	if v.menuItem(tr) != nil || out.main.caption.label.Text != "lyrics remain separate" {
		t.Fatal("shader mode did not restore lyrics and hide subtitle controls")
	}
	out.resetVideoModes(true)
	v.update(source, true, .9)
	assertText("Hello test viewer.")
	v.menuItem(tr).ChildMenu.Items[0].Action()
	assertText("")
	if out.main.caption.wrapper.Visible() {
		t.Fatal("lyrics leaked into video when subtitles were off")
	}
	nextSource, err := videomedia.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	v.update(nextSource, true, .9)
	english.Action() // open menu from the prior clip
	if v.selected != noVideoSubtitle {
		t.Fatal("a stale menu selected a track on a different clip")
	}
}
