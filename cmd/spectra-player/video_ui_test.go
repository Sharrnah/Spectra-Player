package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.local/spectra-player/internal/player"
	"fyne.io/fyne/v2/test"
)

// This uses the Fyne test driver: real decoding, controls and both canvases,
// not a claim about a physical monitor, audio device or native GPU driver.
func TestVideoInBothCanvasesAndSwitchToShader(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_VIDEO to supply an actual local video")
	}
	a := test.NewApp()
	t.Cleanup(a.Quit)
	e := player.New()
	t.Cleanup(e.Close)
	tr := func(s string) string { return s }
	out := newVisualOutput(a, tr)
	out.openWindow()
	t.Cleanup(out.closeWindow)
	suspended := false
	v := newVideoPresentation(out, tr, e.MediaPosition, func(s bool) { suspended = s })
	t.Cleanup(v.stop)
	calls := make(chan func(), 4)
	v.dispatch = func(fn func()) { calls <- fn }
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	st := e.Snapshot()
	v.update(st)
	if !v.item.Checked || v.item.Disabled || !suspended {
		t.Fatal("video not selected by default")
	}
	select {
	case show := <-calls:
		show()
	case <-time.After(4 * time.Second):
		t.Fatal("no video frame")
	}
	if !out.main.frame.Visible() || !out.extra.frame.Visible() || out.main.frame.Image != out.extra.frame.Image || out.last.Bounds().Dx() != st.Video.Width {
		t.Fatal("expected same decoded video in both canvases")
	}
	rev := st.ClockRevision
	v.item.Action()
	if v.item.Checked || suspended || !e.Snapshot().Playing || e.Snapshot().ClockRevision != rev {
		t.Fatal("shader toggle restarted transport")
	}
	v.item.Action()
	if !v.item.Checked || !suspended || e.Snapshot().ClockRevision != rev {
		t.Fatal("video toggle restarted transport")
	}
	if err := e.Load(filepath.Join("..", "..", "internal", "player", "testdata", "Orbit-Test.mp3")); err != nil {
		t.Fatal(err)
	}
	v.update(e.Snapshot())
	if !v.item.Disabled || v.item.Checked || suspended {
		t.Fatal("music didn't return to shader")
	}
}

func TestVideoSeekRetainsFrame(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_VIDEO to supply an actual local video")
	}
	a := test.NewApp()
	t.Cleanup(a.Quit)
	e := player.New()
	t.Cleanup(e.Close)
	tr := func(s string) string { return s }
	out := newVisualOutput(a, tr)
	out.openWindow()
	t.Cleanup(out.closeWindow)
	v := newVideoPresentation(out, tr, e.MediaPosition, func(bool) {})
	t.Cleanup(v.stop)
	calls := make(chan func(), 4)
	v.dispatch = func(fn func()) { calls <- fn }
	nextFrame := func() func() {
		t.Helper()
		select {
		case show := <-calls:
			return show
		case <-time.After(4 * time.Second):
			t.Fatal("no video frame")
			return nil
		}
	}
	assertFrame := func(want *image.RGBA) {
		t.Helper()
		if want == nil || out.last != want || out.main.frame.Image != want || out.extra.frame.Image != want ||
			!out.main.frame.Visible() || !out.extra.frame.Visible() || out.main.info.Visible() || out.extra.info.Visible() {
			t.Fatal("both canvases should show the same video frame without loading status")
		}
	}
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	st := e.Snapshot()
	v.update(st)
	nextFrame()()
	previous := out.last
	assertFrame(previous)

	if err := e.Seek(st.Duration / 3); err != nil {
		t.Fatal(err)
	}
	v.update(e.Snapshot())
	assertFrame(previous)
	firstSeek := nextFrame()

	if err := e.Seek(st.Duration * 2 / 3); err != nil {
		t.Fatal(err)
	}
	seeked := e.Snapshot()
	v.update(seeked)
	firstSeek()
	assertFrame(previous)
	nextFrame()()
	if out.last == previous {
		t.Fatal("latest seek didn't replace the retained frame")
	}
	assertFrame(out.last)
	if result := e.Snapshot(); result.Playing || result.Position != seeked.Position {
		t.Fatal("video seek changed paused audio transport")
	}

	// Reopening the pathname starts a new clip, not another same-clip seek.
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	v.update(e.Snapshot())
	if out.last != nil || out.main.frame.Visible() || out.extra.frame.Visible() ||
		!out.main.info.Visible() || !out.extra.info.Visible() {
		t.Fatal("new clip should show loading, never a frame from the previous decoder")
	}
}

func TestVideoFullscreenPresentationTargetsOnlyDetachedView(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	out := newVisualOutput(a, func(s string) string { return s })
	out.setVideoMode(true)
	before := image.NewRGBA(image.Rect(0, 0, 32, 18))
	fullscreen := image.NewRGBA(before.Rect)
	out.showFrame(before)
	out.openFullscreen()
	t.Cleanup(out.closeWindow)
	out.showFrame(fullscreen)
	if out.main.frame.Visible() || out.main.info.Text != detachedVideoStatus || out.main.frame.Image == fullscreen {
		t.Fatal("covered main canvas must not upload fullscreen video frames")
	}
	if !out.extra.frame.Visible() || out.extra.frame.Image != fullscreen {
		t.Fatal("fullscreen canvas isn't showing the latest frame")
	}
	out.fullscreen.set(false)
	if !out.main.frame.Visible() || out.main.frame.Image != fullscreen {
		t.Fatal("main canvas should show the latest frame on leaving fullscreen")
	}
	out.fullscreen.set(true)
	out.closeWindow()
	if !out.main.frame.Visible() || out.main.frame.Image != fullscreen {
		t.Fatal("closing the fullscreen window should also restore the main video")
	}

	out.openFullscreen()
	out.setVideoMode(false)
	nextShader := image.NewRGBA(before.Rect)
	out.showFrame(nextShader)
	if !out.main.frame.Visible() || out.main.frame.Image != nextShader || out.extra.frame.Image != nextShader {
		t.Fatal("shader presentation must still update both canvases")
	}
}
