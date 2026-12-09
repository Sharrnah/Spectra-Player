package main

import (
	"context"
	"sync/atomic"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
)

// UI-thread state. Both views share one decoder and the audio transport;
// changing which views consume frames does not restart audio or other views.
type videoPresentation struct {
	output         *visualOutput
	tr             func(string) string
	clock          func() float64
	suspendShader  func(bool)
	refreshMenu    func()
	dispatch       func(func())
	source         *videomedia.Source
	cancel         context.CancelFunc
	revision       uint64
	hardwareDecode bool
	decodeMode     videomedia.DecodeMode
}

func newVideoPresentation(output *visualOutput, tr func(string) string, clock func() float64, suspend func(bool)) *videoPresentation {
	v := &videoPresentation{
		output: output, tr: tr, clock: clock, suspendShader: suspend, dispatch: fyne.Do,
		hardwareDecode: output.app.Preferences().BoolWithFallback(videoHardwareDecodePref, true),
	}
	output.windowChanged = func() {
		v.sync(v.clock(), false)
		v.onModeChanged()
	}
	return v
}

func (v *videoPresentation) update(s player.Snapshot) {
	if v.source == s.Video && (v.source == nil || v.revision == s.ClockRevision) {
		return
	}
	changedClip := v.source != s.Video
	hadDecodeMode := v.decodeMode != ""
	if changedClip {
		v.source = s.Video
		v.output.showVideoStatus("")
		v.output.resetVideoModes(s.Video != nil)
	}
	v.revision = s.ClockRevision
	v.sync(s.Position, true)
	if changedClip || hadDecodeMode {
		v.onModeChanged()
	}
}

func (v *videoPresentation) choosePicture(target pictureTarget, video bool) {
	if v.source == nil || (target == detachedPicture && v.output.extra == nil) || v.output.showsVideo(target) == video {
		return
	}
	v.output.setVideoMode(target, video)
	v.sync(v.clock(), false)
	v.onModeChanged()
}

func (v *videoPresentation) onModeChanged() {
	if v.refreshMenu != nil {
		v.refreshMenu()
	}
}

func (v *videoPresentation) stop() {
	v.decodeMode = ""
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

func (v *videoPresentation) close() {
	v.output.windowChanged = nil
	v.stop()
	v.output.showVideoStatus("")
}

func (v *videoPresentation) sync(pos float64, restart bool) {
	v.suspendShader(!v.output.wantsShaders())
	if v.source == nil || !v.output.wantsVideo() {
		v.stop()
		v.output.showVideoStatus("")
		return
	}
	if v.cancel != nil && !restart {
		// One view can drop or join video without disturbing the other.
		return
	}
	v.restartDecoder(pos)
}

func (v *videoPresentation) restartDecoder(pos float64) {
	v.stop()
	// A decoder restart retains the existing shared frame, including on seek.
	if v.output.lastVideo == nil {
		v.output.showVideoStatus(v.tr("Video wird geladen …"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	var latest atomic.Pointer[videomedia.Frame]
	v.cancel = func() {
		cancel()
		latest.Swap(nil).Release()
	}
	source := v.source
	options := v.frameOptions(ctx)
	pos = min(pos, max(0, source.Seconds-1.0/videomedia.FPS))
	go func() {
		// Coalesce on a slow UI; do not retain a queue of full-sized frames.
		var queued atomic.Bool
		err := source.FramesWithOptions(ctx, pos, v.clock, func(frame *videomedia.Frame) {
			latest.Swap(frame).Release()
			if ctx.Err() != nil {
				latest.Swap(nil).Release()
				return
			}
			if queued.CompareAndSwap(false, true) {
				v.dispatch(func() {
					queued.Store(false)
					if f := latest.Swap(nil); ctx.Err() == nil && f != nil && v.clock()-f.Position <= videomedia.MaxFrameLateness {
						v.output.presentVideoFrame(f)
					} else {
						f.Release()
					}
				})
			}
		}, options)
		if err != nil && ctx.Err() == nil {
			v.dispatch(func() {
				if ctx.Err() == nil {
					v.stop()
					v.onModeChanged()
					v.output.showVideoStatus(v.tr("Videobild nicht verfügbar. Im Visuals-Menü zum Shader wechseln."))
				}
			})
		}
	}()
}
