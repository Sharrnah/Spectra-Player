package main

import (
	"context"
	"fmt"

	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
)

const videoHardwareDecodePref = "video-hardware-decode"

// The setting belongs to the single decoder, not to an individual canvas.
// Either window can change it, even while that window is showing shaders.
func (v *videoPresentation) hardwareDecodeMenuItems() []*fyne.MenuItem {
	if v.source == nil {
		return nil
	}
	toggle := fyne.NewMenuItem(v.tr("Hardwarebeschleunigung für Videos"), func() {
		v.setHardwareDecode(!v.hardwareDecode)
	})
	toggle.Checked = v.hardwareDecode
	items := []*fyne.MenuItem{toggle}
	if !v.hardwareDecode {
		return items
	}

	var route string
	switch v.decodeMode {
	case videomedia.DecodeModeSoftware:
		route = v.tr("Videodekodierung: CPU")
	case videomedia.DecodeModeD3D11VA:
		route = fmt.Sprintf(v.tr("Videodekodierung: GPU (%s)"), "D3D11VA")
	case videomedia.DecodeModeVAAPI:
		route = fmt.Sprintf(v.tr("Videodekodierung: GPU (%s)"), "VA-API")
	default:
		// The enabled checkmark is the user's preference, not proof that
		// any frame has actually been hardware decoded.
		return items
	}
	status := fyne.NewMenuItem(route, nil)
	status.Disabled = true
	return append(items, status)
}

func (v *videoPresentation) setHardwareDecode(enabled bool) {
	if v.hardwareDecode == enabled {
		return
	}
	v.hardwareDecode = enabled
	v.output.app.Preferences().SetBool(videoHardwareDecodePref, enabled)
	if v.source != nil && v.output.wantsVideo() {
		v.restartDecoder(v.clock())
	}
	v.onModeChanged()
}

func (v *videoPresentation) frameOptions(ctx context.Context) videomedia.FrameOptions {
	options := videomedia.FrameOptions{HardwareDecode: v.hardwareDecode}
	if v.hardwareDecode {
		options.DecodeModeChanged = func(mode videomedia.DecodeMode) {
			v.dispatch(func() {
				if ctx.Err() == nil && v.decodeMode != mode {
					v.decodeMode = mode
					v.onModeChanged()
				}
			})
		}
	}
	return options
}
