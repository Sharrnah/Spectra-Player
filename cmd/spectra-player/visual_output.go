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

type pictureTarget int

const (
	mainPicture pictureTarget = iota
	detachedPicture
)

// visualOutput routes a shared shader image and a shared video image to
// independent canvases. No second decoder, shader renderer, or audio clock.
type visualOutput struct {
	app           fyne.App
	tr            func(string) string
	main, extra   *visualView
	window        fyne.Window
	fullscreen    *visualFullscreen
	contextMenu   func(fyne.Window, *fyne.MenuItem) *fyne.Menu
	windowChanged func()
	last          *image.RGBA // Shader frame only.
	lastVideo     *videomedia.Frame
	status        string // Shader status only.
	videoStatus   string
	lyric, next   string
	subtitle      string
	videoModes    [2]bool // Main and detached share a source, not a picture choice.
	detachedOnly  bool    // Suppresses duplicate video uploads while fullscreen.
	anchor        fyne.Position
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
	if !v.showsVideo(mainPicture) {
		v.main.showStatus(message)
	}
	if v.extra != nil && !v.showsVideo(detachedPicture) {
		v.extra.showStatus(message)
	}
}

func (v *visualOutput) showFrame(next *image.RGBA) {
	v.last = next
	if !v.showsVideo(mainPicture) {
		v.main.showFrame(next)
	}
	if v.extra != nil && !v.showsVideo(detachedPicture) {
		v.extra.showFrame(next)
	}
}

func (v *visualOutput) showVideoStatus(message string) {
	prior := v.lastVideo
	v.lastVideo, v.videoStatus = nil, message
	if v.showsVideo(mainPicture) && !v.detachedOnly {
		v.main.showStatus(message)
	}
	if v.extra != nil && v.showsVideo(detachedPicture) {
		v.extra.showStatus(message)
	}
	prior.Release()
}

// Fyne uploads on the UI thread. Release only after every canvas has
// detached from the old video frame, so decode cannot overwrite it.
func (v *visualOutput) presentVideoFrame(next *videomedia.Frame) {
	if useWindowMaximize && v.fullscreen != nil {
		// Native title-bar actions may change state outside our F11 handler.
		v.updateVideoDestination()
	}
	prior := v.lastVideo
	v.lastVideo = next
	if v.showsVideo(mainPicture) && !v.detachedOnly {
		v.main.showFrame(next.Image)
	}
	if v.extra != nil && v.showsVideo(detachedPicture) {
		v.extra.showFrame(next.Image)
	}
	prior.Release()
}

func (v *visualOutput) showsVideo(target pictureTarget) bool { return v.videoModes[target] }

func (v *visualOutput) wantsVideo() bool {
	return v.showsVideo(mainPicture) || v.extra != nil && v.showsVideo(detachedPicture)
}

func (v *visualOutput) wantsShaders() bool {
	return !v.showsVideo(mainPicture) || v.extra != nil && !v.showsVideo(detachedPicture)
}

func (v *visualOutput) setVideoMode(target pictureTarget, enabled bool) {
	v.videoModes[target] = enabled
	wasDetachedOnly := v.detachedOnly
	v.detachedOnly = v.onlyDetachedVideo()
	if target == mainPicture || wasDetachedOnly != v.detachedOnly {
		v.showPicture(v.main, mainPicture)
	}
	if target == detachedPicture && v.extra != nil {
		v.showPicture(v.extra, detachedPicture)
	}
}

func (v *visualOutput) resetVideoModes(enabled bool) {
	v.videoModes = [2]bool{enabled, enabled}
	v.refreshPictures()
}

func (v *visualOutput) refreshPictures() {
	v.detachedOnly = v.onlyDetachedVideo()
	v.showPicture(v.main, mainPicture)
	if v.extra != nil {
		v.showPicture(v.extra, detachedPicture)
	}
}

// A fullscreen video window owns video uploads when both pictures are
// videos. A shader intentionally selected in the main window stays live.
func (v *visualOutput) onlyDetachedVideo() bool {
	return v.showsVideo(mainPicture) && v.showsVideo(detachedPicture) &&
		v.fullscreen != nil && v.fullscreen.active()
}

func (v *visualOutput) updateVideoDestination() {
	detachedOnly := v.onlyDetachedVideo()
	if v.detachedOnly != detachedOnly {
		v.detachedOnly = detachedOnly
		v.showPicture(v.main, mainPicture)
	}
}

func (v *visualOutput) showPicture(view *visualView, target pictureTarget) {
	switch {
	case target == mainPicture && v.detachedOnly:
		view.showStatus(v.tr(detachedVideoStatus))
	case v.showsVideo(target):
		if v.lastVideo != nil {
			view.showFrame(v.lastVideo.Image)
		} else {
			view.showStatus(v.videoStatus)
		}
	case v.last != nil:
		view.showFrame(v.last)
	default:
		view.showStatus(v.status)
	}
	v.applyCaptions(view, target)
}

func (v *visualOutput) showLyrics(current, next string) {
	v.lyric, v.next = current, next
	v.refreshCaptions()
}

func (v *visualOutput) showVideoSubtitle(text string) {
	if v.subtitle != text {
		v.subtitle = text
		v.refreshCaptions()
	}
}

func (v *visualOutput) refreshCaptions() {
	v.applyCaptions(v.main, mainPicture)
	if v.extra != nil {
		v.applyCaptions(v.extra, detachedPicture)
	}
}

// Subtitles follow the picture on each canvas; lyric timing is independent.
func (v *visualOutput) applyCaptions(view *visualView, target pictureTarget) {
	if v.showsVideo(target) {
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
	v.configureLyricDrag(output.caption)
	v.showPicture(output, detachedPicture)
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
		if v.windowChanged != nil {
			v.windowChanged()
		}
	})
	window.Show()
	if v.windowChanged != nil {
		v.windowChanged()
	}
}
