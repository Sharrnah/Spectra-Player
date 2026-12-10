package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2/test"
)

// This uses the Fyne test driver: real decoding, controls and both canvases,
// not a claim about a physical monitor, audio device or native GPU driver.
func TestVideoCanvasesSwitchIndependently(t *testing.T) {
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
	t.Cleanup(v.close)
	calls := make(chan func(), 4)
	v.dispatch = func(fn func()) { calls <- fn }
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	st := e.Snapshot()
	v.update(st)
	if !out.showsVideo(mainPicture) || !out.showsVideo(detachedPicture) || !suspended {
		t.Fatal("video not selected by default")
	}
	// With automatic decoding, route status can be dispatched before a frame.
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	for out.lastVideo == nil {
		select {
		case callback := <-calls:
			callback()
		case <-timer.C:
			t.Fatal("no video frame")
		}
	}
	if !out.main.frame.Visible() || !out.extra.frame.Visible() || out.main.frame.Image != out.extra.frame.Image ||
		out.lastVideo == nil || out.lastVideo.Image.Bounds().Dx() != st.Video.Width {
		t.Fatal("expected same decoded video in both canvases")
	}
	rev := st.ClockRevision
	lastVideo := out.lastVideo.Image
	shader := image.NewRGBA(image.Rect(0, 0, 20, 10))
	stops := 0
	stop := v.cancel
	v.cancel = func() {
		stops++
		stop()
	}

	v.choosePicture(mainPicture, false)
	out.showFrame(shader)
	if out.showsVideo(mainPicture) || !out.showsVideo(detachedPicture) || suspended || stops != 0 ||
		out.main.frame.Image != shader || out.extra.frame.Image != lastVideo {
		t.Fatal("switching main to shader affected detached video or its decoder")
	}
	v.choosePicture(mainPicture, true)
	v.choosePicture(detachedPicture, false)
	if !out.showsVideo(mainPicture) || out.showsVideo(detachedPicture) || suspended || stops != 0 ||
		out.main.frame.Image != lastVideo || out.extra.frame.Image != shader {
		t.Fatal("switching detached to shader affected video in the player")
	}
	if e.Snapshot().ClockRevision != rev || e.Snapshot().Playing != st.Playing {
		t.Fatal("picture changes altered the audio transport")
	}

	out.closeWindow()
	if !suspended || stops != 0 {
		t.Fatal("only the main video is visible, so only shaders should suspend")
	}
	out.openWindow()
	if out.showsVideo(detachedPicture) || suspended || out.extra.frame.Image != shader || stops != 0 {
		t.Fatal("reopening during this clip must retain the detached shader choice")
	}
	v.choosePicture(mainPicture, false)
	if suspended || stops != 1 || out.lastVideo != nil || out.main.frame.Image != shader || out.extra.frame.Image != shader {
		t.Fatal("both shader views should stop video and detach its frame")
	}

	v.choosePicture(detachedPicture, true)
	if v.cancel == nil || suspended {
		t.Fatal("a detached video must start decoding while main still uses shaders")
	}
	out.closeWindow()
	if v.cancel != nil || suspended {
		t.Fatal("closing the only video view should stop its decoder")
	}
	if err := e.Load(filepath.Join("..", "..", "internal", "player", "testdata", "Orbit-Test.mp3")); err != nil {
		t.Fatal(err)
	}
	v.update(e.Snapshot())
	if out.wantsVideo() || out.showsVideo(detachedPicture) || suspended {
		t.Fatal("audio-only playback must put both views back on shaders")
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
	// This test holds a queued frame across a second seek. Keep the queue
	// frame-only; automatic decoder route reporting is tested separately.
	a.Preferences().SetBool(videoHardwareDecodePref, false)
	v := newVideoPresentation(out, tr, e.MediaPosition, func(bool) {})
	t.Cleanup(v.close)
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
		if want == nil || out.lastVideo == nil || out.lastVideo.Image != want || out.main.frame.Image != want || out.extra.frame.Image != want ||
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
	previous := out.lastVideo.Image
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
	if out.lastVideo == nil || out.lastVideo.Image == previous {
		t.Fatal("latest seek didn't replace the retained frame")
	}
	assertFrame(out.lastVideo.Image)
	if result := e.Snapshot(); result.Playing || result.Position != seeked.Position {
		t.Fatal("video seek changed paused audio transport")
	}

	// Reopening the pathname starts a new clip, not another same-clip seek.
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	v.update(e.Snapshot())
	if out.lastVideo != nil || out.main.frame.Visible() || out.extra.frame.Visible() ||
		!out.main.info.Visible() || !out.extra.info.Visible() {
		t.Fatal("new clip should show loading, never a frame from the previous decoder")
	}
}

func TestVideoFullscreenPresentationTargetsOnlyDetachedView(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	out := newVisualOutput(a, func(s string) string { return s })
	out.resetVideoModes(true)
	before := image.NewRGBA(image.Rect(0, 0, 32, 18))
	fullscreen := image.NewRGBA(before.Rect)
	out.presentVideoFrame(&videomedia.Frame{Image: before})
	out.openFullscreen()
	t.Cleanup(out.closeWindow)
	out.presentVideoFrame(&videomedia.Frame{Image: fullscreen})
	if out.main.frame.Visible() || out.main.info.Text != detachedVideoStatus || out.main.frame.Image == fullscreen {
		t.Fatal("covered main canvas must not upload fullscreen video frames")
	}
	if !out.extra.frame.Visible() || out.extra.frame.Image != fullscreen {
		t.Fatal("fullscreen canvas isn't showing the latest frame")
	}
	out.setVideoMode(mainPicture, false)
	shader := image.NewRGBA(before.Rect)
	out.showFrame(shader)
	nextVideo := image.NewRGBA(before.Rect)
	out.presentVideoFrame(&videomedia.Frame{Image: nextVideo})
	if out.detachedOnly || !out.main.frame.Visible() || out.main.frame.Image != shader || out.extra.frame.Image != nextVideo {
		t.Fatal("a fullscreen video must not suppress the explicitly selected shader in the player")
	}
	out.setVideoMode(mainPicture, true)
	fullscreen = nextVideo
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
	out.resetVideoModes(false)
	nextShader := image.NewRGBA(before.Rect)
	out.showFrame(nextShader)
	if !out.main.frame.Visible() || out.main.frame.Image != nextShader || out.extra.frame.Image != nextShader {
		t.Fatal("shader presentation must still update both canvases")
	}
}
