package main

import (
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

type visualView struct {
	content fyne.CanvasObject
	frame   *canvas.Image
	info    *widget.Label
	caption *lyricCaption
}

func newVisualView() *visualView {
	frame := canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	frame.FillMode = canvas.ImageFillContain
	// Let the GPU fit video frames instead of CPU-resampling both windows.
	frame.ScaleMode = canvas.ImageScaleFastest
	frame.SetMinSize(fyne.NewSize(360, 202))
	frame.Hide()
	info := widget.NewLabel("")
	info.Alignment, info.Wrapping = fyne.TextAlignCenter, fyne.TextWrapWord
	back := canvas.NewRectangle(color.NRGBA{R: 8, G: 9, B: 16, A: 255})
	caption := newLyricCaption()
	return &visualView{
		content: container.NewStack(back, frame, container.NewCenter(info), caption.wrapper),
		frame:   frame,
		info:    info,
		caption: caption,
	}
}

func (v *visualView) showFrame(next *image.RGBA) {
	v.frame.Image = next
	if !v.frame.Visible() {
		v.info.Hide()
		v.frame.Show()
	}
	v.frame.Refresh()
	if bounds := next.Bounds(); !bounds.Empty() {
		v.caption.setAspect(float32(bounds.Dx()) / float32(bounds.Dy()))
	}
}

func (v *visualView) showStatus(message string) {
	v.frame.Hide()
	v.caption.setAspect(0)
	v.info.SetText(message)
	v.info.Show()
}

// visualOutput fans out immutable images from the one renderer. Both canvases
// use their own Fyne image object, but no second shader or audio clock.
type visualOutput struct {
	app         fyne.App
	tr          func(string) string
	main, extra *visualView
	window      fyne.Window
	last        *image.RGBA
	status      string
	lyric, next string
	anchor      fyne.Position
}

func newVisualOutput(app fyne.App, tr func(string) string) *visualOutput {
	v := &visualOutput{app: app, tr: tr, anchor: loadLyricAnchor(app.Preferences())}
	v.main = newVisualView()
	v.configureLyricDrag(v.main.caption)
	v.showStatus(tr("Visualisierung startet …"))
	return v
}

func (v *visualOutput) showStatus(message string) {
	v.last, v.status = nil, message
	v.main.showStatus(message)
	if v.extra != nil {
		v.extra.showStatus(message)
	}
}

func (v *visualOutput) showFrame(next *image.RGBA) {
	v.last = next
	v.main.showFrame(next)
	if v.extra != nil {
		v.extra.showFrame(next)
	}
}

func (v *visualOutput) showLyrics(current, next string) {
	v.lyric, v.next = current, next
	v.main.caption.setText(current, next)
	if v.extra != nil {
		v.extra.caption.setText(current, next)
	}
}

func (v *visualOutput) configureLyricDrag(caption *lyricCaption) {
	caption.setAnchor(v.anchor)
	caption.movable.move = func(delta fyne.Delta) {
		v.placeLyric(caption.layout.anchorAfterDrag(delta))
	}
	caption.movable.end = v.saveLyricPlacement
}

func (v *visualOutput) placeLyric(anchor fyne.Position) {
	v.anchor = anchor
	v.main.caption.setAnchor(anchor)
	if v.extra != nil {
		v.extra.caption.setAnchor(anchor)
	}
}

func (v *visualOutput) saveLyricPlacement() {
	v.app.Preferences().SetFloatList(lyricPlacementPref, []float64{float64(v.anchor.X), float64(v.anchor.Y)})
}

func (v *visualOutput) resetLyricPlacement() {
	v.placeLyric(defaultLyricAnchor())
	v.saveLyricPlacement()
}

// Closing the master exits Fyne's event loop without closing the secondary
// window first. Close it explicitly so its saved windowed geometry survives.
func (v *visualOutput) closeWindow() {
	if v.window != nil {
		v.window.Close()
	}
}

func (v *visualOutput) openWindow() {
	if v.window != nil {
		v.window.RequestFocus()
		return
	}
	window := v.app.NewWindow(v.tr("Spectra Visuals"))
	output := newVisualView()
	v.window, v.extra = window, output
	if v.last != nil {
		output.showFrame(v.last)
	} else {
		output.showStatus(v.status)
	}
	v.configureLyricDrag(output.caption)
	output.caption.setText(v.lyric, v.next)
	window.SetContent(output.content)
	geometry := restoreWindowSize(window, v.app.Preferences(), "visuals-window-size", fyne.NewSize(800, 450))
	window.Canvas().SetOnTypedKey(func(key *fyne.KeyEvent) {
		switch key.Name {
		case fyne.KeyF11:
			geometry.fullScreen(window, !window.FullScreen())
		case fyne.KeyEscape:
			if window.FullScreen() {
				geometry.fullScreen(window, false)
			} else {
				window.Close()
			}
		}
	})
	window.SetOnClosed(func() {
		geometry.save(window)
		v.window, v.extra = nil, nil
	})
	window.Show()
}
