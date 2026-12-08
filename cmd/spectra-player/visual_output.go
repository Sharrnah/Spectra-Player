package main

import (
	"image"
	"image/color"
	"log"

	"example.local/spectra-player/internal/videomedia"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/go-gl/glfw/v3.4/glfw"
)

const detachedVideoStatus = "Video läuft im separaten Fenster."

type visualView struct {
	content           fyne.CanvasObject
	frame             *canvas.Image
	info              *widget.Label
	caption, subtitle *lyricCaption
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
	caption, subtitle := newLyricCaption(), newLyricCaption()
	return &visualView{
		content:  container.NewStack(back, frame, container.NewCenter(info), caption.wrapper, subtitle.wrapper),
		frame:    frame,
		info:     info,
		caption:  caption,
		subtitle: subtitle,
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
		aspect := float32(bounds.Dx()) / float32(bounds.Dy())
		v.caption.setAspect(aspect)
		v.subtitle.setAspect(aspect)
	}
}

func (v *visualView) showStatus(message string) {
	v.frame.Hide()
	v.frame.Image = nil // Never retain a decoder buffer in a hidden canvas.
	v.caption.setAspect(0)
	v.subtitle.setAspect(0)
	v.info.SetText(message)
	v.info.Show()
}

// visualOutput fans out immutable images from the one renderer. Both canvases
// use their own Fyne image object, but no second shader or audio clock.
type visualOutput struct {
	app          fyne.App
	tr           func(string) string
	main, extra  *visualView
	window       fyne.Window
	fullscreen   *visualFullscreen
	contextMenu  func(fyne.Window, *fyne.MenuItem) *fyne.Menu
	last         *image.RGBA
	lastVideo    *videomedia.Frame
	status       string
	lyric, next  string
	subtitle     string
	videoCaption bool
	videoMode    bool
	detachedOnly bool
	anchor       fyne.Position
}

func newVisualOutput(app fyne.App, tr func(string) string) *visualOutput {
	v := &visualOutput{app: app, tr: tr, anchor: loadLyricAnchor(app.Preferences())}
	v.main = newVisualView()
	v.configureLyricDrag(v.main.caption)
	v.showStatus(tr("Visualisierung startet …"))
	return v
}

func (v *visualOutput) showStatus(message string) {
	prior := v.lastVideo
	v.last, v.lastVideo, v.status = nil, nil, message
	if !v.detachedOnly {
		v.main.showStatus(message)
	}
	if v.extra != nil {
		v.extra.showStatus(message)
	}
	prior.Release()
}

func (v *visualOutput) showFrame(next *image.RGBA) {
	v.replaceFrame(next, nil)
}

func (v *visualOutput) presentVideoFrame(next *videomedia.Frame) {
	v.replaceFrame(next.Image, next)
}

// Fyne uploads on the UI thread. Release only after the active canvas objects
// point to the replacement, so decode cannot overwrite an image during upload.
func (v *visualOutput) replaceFrame(next *image.RGBA, video *videomedia.Frame) {
	if useWindowMaximize && v.videoMode && v.fullscreen != nil {
		// The native title-bar button can change the state without an F11 action.
		v.updateVideoDestination()
	}
	prior := v.lastVideo
	v.last, v.lastVideo = next, video
	if !v.detachedOnly {
		v.main.showFrame(next)
	}
	if v.extra != nil {
		v.extra.showFrame(next)
	}
	prior.Release()
}

func (v *visualOutput) setVideoMode(enabled bool) {
	v.videoMode = enabled
	v.updateVideoDestination()
}

// The fullscreen window owns video presentation. Fyne otherwise refreshes
// two GL canvases and uploads the same texture twice for every frame, even
// while the player is behind fullscreen. Windowed video and shaders are unchanged.
func (v *visualOutput) updateVideoDestination() {
	detached := v.videoMode && v.fullscreen != nil && v.fullscreen.active()
	if v.detachedOnly == detached {
		return
	}
	v.detachedOnly = detached
	if detached {
		v.main.showStatus(v.tr(detachedVideoStatus))
	} else if v.last != nil {
		v.main.showFrame(v.last)
	} else {
		v.main.showStatus(v.status)
	}
}

func (v *visualOutput) showLyrics(current, next string) {
	v.lyric, v.next = current, next
	v.applyCaptions(v.main)
	if v.extra != nil {
		v.applyCaptions(v.extra)
	}
}

// Video captions have independent content, selection and timing. They share
// only the visual layout with lyrics, which are hidden in video mode.
func (v *visualOutput) showVideoSubtitle(video bool, text string) {
	if v.videoCaption == video && v.subtitle == text {
		return
	}
	v.videoCaption, v.subtitle = video, text
	v.applyCaptions(v.main)
	if v.extra != nil {
		v.applyCaptions(v.extra)
	}
}

func (v *visualOutput) applyCaptions(view *visualView) {
	if v.videoCaption {
		view.caption.setText("", "")
		view.subtitle.setText(v.subtitle, "")
	} else {
		view.subtitle.setText("", "")
		view.caption.setText(v.lyric, v.next)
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

func (v *visualOutput) openFullscreen() {
	v.openWindow()
	v.fullscreen.set(true)
}

type visualFullscreen struct {
	window       fyne.Window
	geometry     windowGeometry
	tr           func(string) string
	onChange     func()
	nativeActive func(fyne.Window) (bool, bool)
	nativeSet    func(fyne.Window, bool) (bool, error)
}

func (f *visualFullscreen) active() bool {
	if active, supported := f.nativeActive(f.window); supported {
		return active
	}
	return f.window.FullScreen()
}

func (f *visualFullscreen) set(on bool) {
	if f.active() == on {
		return
	}
	if on {
		f.geometry.save(f.window)
	}
	handled, err := f.nativeSet(f.window, on)
	if err != nil {
		log.Printf("Change visual window mode: %v", err)
		return
	}
	if !handled {
		f.geometry.fullScreen(f.window, on)
	}
	if f.onChange != nil {
		f.onChange()
	}
}

func (f *visualFullscreen) toggle() { f.set(!f.active()) }

func (f *visualFullscreen) menuItem() *fyne.MenuItem {
	label := "Vollbild"
	if f.active() {
		label = "Vollbild verlassen"
	}
	if _, supported := f.nativeActive(f.window); supported {
		label = "Fenster maximieren"
		if f.active() {
			label = "Fenster wiederherstellen"
		}
	}
	// Let Fyne finish processing the menu click before changing the native window.
	return command(f.tr(label), fyne.KeyF11, 0, func() { fyne.Do(f.toggle) })
}

func (f *visualFullscreen) key(event *fyne.KeyEvent) {
	if f.window.Canvas().Overlays().Top() != nil {
		return
	}
	switch event.Name {
	case fyne.KeyF11:
		f.toggle()
	case fyne.KeyEscape:
		if f.active() {
			f.set(false)
		} else {
			f.window.Close()
		}
	}
}

// A double-click should not move the visuals to an unrelated screen. Fyne's
// desktop driver chooses the window's current monitor on Windows and X11 but
// cannot do so on Wayland (where explicit menu and keyboard commands remain).
func (f *visualFullscreen) doubleTap() {
	if f.active() {
		f.set(false)
		return
	}
	if _, desktopDriver := fyne.CurrentApp().Driver().(desktop.Driver); !desktopDriver {
		return
	}
	switch glfw.GetPlatform() {
	case glfw.PlatformWin32, glfw.PlatformX11:
		f.set(true)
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
	v.applyCaptions(output)
	fullscreen := &visualFullscreen{
		window: window, tr: v.tr, onChange: v.updateVideoDestination,
		nativeActive: nativeMaximized, nativeSet: setNativeMaximized,
	}
	v.fullscreen = fullscreen
	surface := newVisualControls(window, output.content, func() *fyne.Menu {
		item := fullscreen.menuItem()
		if v.contextMenu != nil {
			return v.contextMenu(window, item)
		}
		return fyne.NewMenu(v.tr("Visuals"), item)
	})
	surface.onKey, surface.onDoubleTap = fullscreen.key, fullscreen.doubleTap
	window.SetContent(surface)
	fullscreen.geometry = restoreWindowSize(window, v.app.Preferences(), "visuals-window-size", fyne.NewSize(800, 450))
	window.Canvas().SetOnTypedKey(fullscreen.key)
	window.SetOnClosed(func() {
		if !fullscreen.active() {
			fullscreen.geometry.save(window)
		}
		output.frame.Image = nil
		v.window, v.extra, v.fullscreen = nil, nil, nil
		v.updateVideoDestination()
	})
	window.Show()
}
