package main

import (
	"context"
	"image"
	"os"
	"testing"
	"time"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2/test"
)

func TestVideoHardwareMenuPreferenceAndReportedRoute(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	tr := func(s string) string { return s }
	out := newVisualOutput(a, tr)
	out.openWindow()
	t.Cleanup(out.closeWindow)
	shaderCalls := 0
	v := newVideoPresentation(out, tr, func() float64 { return 0 }, func(bool) { shaderCalls++ })
	t.Cleanup(v.close)

	if len(v.hardwareDecodeMenuItems()) != 0 || v.hardwareDecode {
		t.Fatal("audio-only playback should hide the default-off option")
	}
	v.source = &videomedia.Source{}
	item := v.hardwareDecodeMenuItems()[0]
	if item.Checked {
		t.Fatal("option did not default off")
	}
	item.Action()
	if len(v.hardwareDecodeMenuItems()) != 1 || !v.hardwareDecodeMenuItems()[0].Checked ||
		!a.Preferences().Bool(videoHardwareDecodePref) || v.cancel != nil || shaderCalls != 0 {
		t.Fatal("saved setting should not start video while both windows show shaders")
	}
	// Reported mode and opt-in are independent. GPU fallback is not shown
	// as hardware acceleration merely because the checkbox is enabled.
	var queued []func()
	v.dispatch = func(fn func()) { queued = append(queued, fn) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	options := v.frameOptions(ctx)
	if !options.HardwareDecode || options.DecodeModeChanged == nil {
		t.Fatal("enabled preference did not reach decoder options")
	}
	options.DecodeModeChanged(videomedia.DecodeModeSoftware)
	queued[0]()
	items := v.hardwareDecodeMenuItems()
	if len(items) != 2 || !items[0].Checked || !items[1].Disabled ||
		items[1].Label != "Videodekodierung: CPU" {
		t.Fatal("actual CPU fallback missing from the enabled option")
	}

	options.DecodeModeChanged(videomedia.DecodeModeD3D11VA)
	queued[1]()
	if got := v.hardwareDecodeMenuItems()[1].Label; got != "Videodekodierung: GPU (D3D11VA)" {
		t.Fatalf("unexpected hardware route: %s", got)
	}
	options.DecodeModeChanged(videomedia.DecodeModeVAAPI)
	cancel()
	queued[2]()
	if v.decodeMode != videomedia.DecodeModeD3D11VA {
		t.Fatal("a cancelled decoder must not overwrite the current reported route")
	}

	reopened := newVideoPresentation(newVisualOutput(a, tr), tr, func() float64 { return 0 }, func(bool) {})
	t.Cleanup(reopened.close)
	if !reopened.hardwareDecode {
		t.Fatal("a new controller did not restore the hardware setting")
	}
	items[0].Action()
	if a.Preferences().Bool(videoHardwareDecodePref) || v.frameOptions(context.Background()).HardwareDecode ||
		len(v.hardwareDecodeMenuItems()) != 1 || shaderCalls != 0 {
		t.Fatal("disabling acceleration did not persist, or altered shader state")
	}
}

// A real decoder and Fyne's test canvas; no physical GPU is required because
// a missing device should fall back. The two view modes must not change.
func TestVideoHardwareToggleKeepsAudioAndPictures(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_VIDEO to exercise a real decoder")
	}
	a := test.NewApp()
	t.Cleanup(a.Quit)
	e := player.New()
	t.Cleanup(e.Close)
	tr := func(s string) string { return s }
	out := newVisualOutput(a, tr)
	out.openWindow()
	t.Cleanup(out.closeWindow)
	shaderCalls := 0
	v := newVideoPresentation(out, tr, e.MediaPosition, func(bool) { shaderCalls++ })
	t.Cleanup(v.close)
	calls := make(chan func(), 8)
	v.dispatch = func(fn func()) { calls <- fn }

	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot()
	v.update(before)
	until := func(done func() bool) {
		t.Helper()
		timer := time.NewTimer(12 * time.Second)
		defer timer.Stop()
		for !done() {
			select {
			case callback := <-calls:
				callback()
			case <-timer.C:
				t.Fatal("decoder did not resume in the selected mode")
			}
		}
	}
	until(func() bool { return out.lastVideo != nil })
	v.choosePicture(mainPicture, false)
	shader := image.NewRGBA(image.Rect(0, 0, 32, 18))
	out.showFrame(shader)
	previous := out.lastVideo
	changes := shaderCalls
	v.hardwareDecodeMenuItems()[0].Action()
	if out.main.frame.Image != shader || out.extra.frame.Image != previous.Image ||
		out.lastVideo != previous || shaderCalls != changes || out.showsVideo(mainPicture) || !out.showsVideo(detachedPicture) {
		t.Fatal("preference change disturbed the two picture modes or blanked the retained frame")
	}
	until(func() bool { return out.lastVideo != nil && out.lastVideo != previous && v.decodeMode != "" })
	got := e.Snapshot()
	if got.ClockRevision != before.ClockRevision || got.Playing != before.Playing || got.Position != before.Position ||
		out.main.frame.Image != shader || out.extra.frame.Image != out.lastVideo.Image {
		t.Fatal("decoder restart changed the audio transport or routed video to the shader view")
	}
}
