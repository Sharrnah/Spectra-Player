package main

import (
	"context"
	"sync/atomic"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
)

// UI-thread state. The detached output shares the same presentation and audio
// transport; opening a window never starts another speaker or video decoder.
type videoPresentation struct {
	output        *visualOutput
	tr            func(string) string
	clock         func() float64
	suspendShader func(bool)
	refreshMenu   func()
	dispatch      func(func())
	shaderReady   bool
	item          *fyne.MenuItem
	source        *videomedia.Source
	cancel        context.CancelFunc
	revision      uint64
	enabled       bool
	hasFrame      bool // a frame from the current clip is still visible
}

func newVideoPresentation(output *visualOutput, tr func(string) string, clock func() float64, suspend func(bool)) *videoPresentation {
	v := &videoPresentation{output: output, tr: tr, clock: clock, suspendShader: suspend, dispatch: fyne.Do}
	v.item = fyne.NewMenuItem(tr("Videobild anzeigen"), func() {
		if v.source == nil {
			return
		}
		v.enabled = !v.enabled
		v.restart(v.clock())
		v.onModeChanged()
	})
	v.item.Disabled = true
	return v
}
func (v *videoPresentation) update(s player.Snapshot) {
	if v.source == s.Video && (v.source == nil || v.revision == s.ClockRevision) {
		return
	}
	changedClip := v.source != s.Video
	if changedClip {
		v.source = s.Video
		v.enabled = s.Video != nil
		v.hasFrame = false
	}
	v.revision = s.ClockRevision
	v.restart(s.Position)
	if changedClip {
		v.onModeChanged()
	}
}

func (v *videoPresentation) onModeChanged() {
	if v.refreshMenu != nil {
		v.refreshMenu()
	}
}
func (v *videoPresentation) stop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}
func (v *videoPresentation) restart(pos float64) {
	v.stop()
	v.suspendShader(v.enabled)
	v.output.setVideoMode(v.enabled)
	v.item.Disabled = v.source == nil
	v.item.Checked = v.enabled
	if !v.enabled {
		v.hasFrame = false
		if v.shaderReady {
			v.output.showStatus(v.tr("Visualisierung startet …"))
		} else {
			v.output.showStatus(v.tr("Visualisierung nicht verfügbar (OpenGL 3.3 nötig)."))
		}
		return
	}
	// Seeking restarts the decoder but not the presentation. Keep the current
	// image on both canvases until this decoder produces the new seek frame.
	if !v.hasFrame {
		v.output.showStatus(v.tr("Video wird geladen …"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	var latest atomic.Pointer[videomedia.Frame]
	v.cancel = func() {
		cancel()
		latest.Swap(nil).Release()
	}
	source := v.source
	pos = min(pos, max(0, source.Seconds-1.0/videomedia.FPS))
	go func() {
		// Coalesce on a slow UI; do not retain a queue of full-sized frames.
		var queued atomic.Bool
		err := source.Frames(ctx, pos, v.clock, func(frame *videomedia.Frame) {
			latest.Swap(frame).Release()
			if ctx.Err() != nil {
				latest.Swap(nil).Release()
				return
			}
			if queued.CompareAndSwap(false, true) {
				v.dispatch(func() {
					queued.Store(false)
					if f := latest.Swap(nil); ctx.Err() == nil && f != nil && v.clock()-f.Position <= videomedia.MaxFrameLateness {
						v.hasFrame = true
						v.output.presentVideoFrame(f)
					} else {
						f.Release()
					}
				})
			}
		})
		if err != nil && ctx.Err() == nil {
			v.dispatch(func() {
				if ctx.Err() == nil {
					v.hasFrame = false
					v.output.showStatus(v.tr("Videobild nicht verfügbar. Im Visuals-Menü zum Shader wechseln."))
				}
			})
		}
	}()
}
