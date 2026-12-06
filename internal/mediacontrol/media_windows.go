//go:build windows && cgo

package mediacontrol

/*
#cgo LDFLAGS: -lruntimeobject -luuid
#include "smtc_windows.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// Controller belongs to the Fyne UI thread. Windows callbacks write commands
// into the native FIFO; this type never calls Fyne from a Windows RPC thread.
type Controller struct {
	native *C.spectra_smtc
	last   State
	valid  bool
}

// Open creates a media session for a visible top-level window.
// Call it after Show, and call Update, Take and Close on the same UI thread.
func Open(window fyne.Window) (controller *Controller, err error) {
	native, ok := window.(driver.NativeWindow)
	if !ok {
		return nil, fmt.Errorf("Windows media controls require a native window")
	}
	native.RunNative(func(context any) {
		win, ok := context.(driver.WindowsWindowContext)
		if !ok || win.HWND == 0 {
			err = fmt.Errorf("Windows media controls require a visible window")
			return
		}
		var out *C.spectra_smtc
		if err = winErr("open", C.spectra_smtc_open(C.uintptr_t(win.HWND), &out)); err == nil {
			controller = &Controller{native: out}
		}
	})
	return controller, err
}

// Update synchronizes metadata and playback capabilities. Equal snapshots are
// cheap: progress-only changes do not cross the COM boundary.
func (c *Controller) Update(state State) error {
	state.TrackID, state.CanSeek, state.Volume, state.Shuffle, state.Loop = "", false, 0, false, ""
	if c == nil || c.native == nil || (c.valid && state == c.last) {
		return nil
	}
	if !c.valid || state.Title != c.last.Title || state.Artist != c.last.Artist || state.Album != c.last.Album {
		title, artist, album := wide(state.Title), wide(state.Artist), wide(state.Album)
		hr := C.spectra_smtc_metadata(c.native, widePointer(title), widePointer(artist), widePointer(album))
		if err := winErr("update metadata", hr); err != nil {
			return err
		}
	}
	hr := C.spectra_smtc_update(c.native, C.enum_spectra_status(state.Status),
		boolFlag(state.CanPlay), boolFlag(state.CanPause), boolFlag(state.CanNext), boolFlag(state.CanPrevious))
	if err := winErr("update playback state", hr); err != nil {
		return err
	}
	c.last, c.valid = state, true
	return nil
}

// UpdateTimeline publishes the media clock without advertising remote seeking.
func (c *Controller) UpdateTimeline(value Timeline) error {
	if c == nil || c.native == nil {
		return nil
	}
	duration := max(value.Duration, 0)
	position := min(max(value.Position, 0), duration)
	return winErr("update timeline", C.spectra_smtc_timeline(c.native, C.int64_t(position.Nanoseconds()/100), C.int64_t(duration.Nanoseconds()/100)))
}

// Take returns the next pending media command, if any.
func (c *Controller) Take() (Command, bool) {
	if c == nil || c.native == nil {
		return 0, false
	}
	command := Command(C.spectra_smtc_take(c.native))
	return command, command != 0
}

// Close releases the native controls and is safe to call again.
func (c *Controller) Close() {
	if c != nil && c.native != nil {
		C.spectra_smtc_close(c.native)
		c.native = nil
	}
}

func wide(text string) []uint16 {
	return append(utf16.Encode([]rune(strings.ReplaceAll(text, "\x00", ""))), 0)
}

func widePointer(text []uint16) *C.wchar_t { return (*C.wchar_t)(unsafe.Pointer(&text[0])) }

func winErr(op string, hr C.int32_t) error {
	if hr < 0 {
		return fmt.Errorf("Windows media controls: %s (HRESULT 0x%08x)", op, uint32(hr))
	}
	return nil
}

func boolFlag(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func (c *Controller) TakeRequest() (Request, bool) {
	command, ok := c.Take()
	return Request{Command: command}, ok
}
