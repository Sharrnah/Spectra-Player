// Package windowmode implements borderless presentation without changing display modes.
package windowmode

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	gwlStyle          = ^uintptr(15) // GWL_STYLE (-16)
	windowDecorations = 0x00cf0000   // WS_OVERLAPPEDWINDOW
	frameChanged      = 0x0020       // SWP_FRAMECHANGED
	keepZOrder        = 0x0004       // SWP_NOZORDER
	noActivate        = 0x0010       // SWP_NOACTIVATE
	keepSizePosition  = 0x0003       // SWP_NOSIZE | SWP_NOMOVE
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	getStyle         = user32.NewProc("GetWindowLongW")
	setStyle         = user32.NewProc("SetWindowLongW")
	getPlacement     = user32.NewProc("GetWindowPlacement")
	setPlacement     = user32.NewProc("SetWindowPlacement")
	monitorForWindow = user32.NewProc("MonitorFromWindow")
	getMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	setPosition      = user32.NewProc("SetWindowPos")
	isZoomed         = user32.NewProc("IsZoomed")
)

type rect struct{ left, top, right, bottom int32 }
type placement struct {
	length, flags, show uint32
	min, max            [2]int32
	normal              rect
}

// Borderless is owned by a single detached window for its lifetime.
type Borderless struct {
	saved       placement
	decorations uintptr
}

func Maximized(hwnd uintptr) bool {
	v, _, _ := isZoomed.Call(hwnd)
	return v != 0
}

func monitorBounds(hwnd uintptr) (rect, error) {
	monitor, _, _ := monitorForWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	var info struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, e := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return rect{}, fmt.Errorf("GetMonitorInfo: %w", e)
	}
	return info.monitor, nil
}

// Set keeps the existing HWND, GL context and display mode. WINDOWPLACEMENT
// (not a saved screen-space rect) also restores a previously maximized window.
func (b *Borderless) Set(hwnd uintptr, on bool) error {
	if on == (b.saved.length != 0) {
		return nil
	}
	if !on {
		return b.restore(hwnd)
	}
	bounds, err := monitorBounds(hwnd)
	if err != nil {
		return err
	}
	var saved placement
	saved.length = uint32(unsafe.Sizeof(saved))
	if ok, _, e := getPlacement.Call(hwnd, uintptr(unsafe.Pointer(&saved))); ok == 0 {
		return fmt.Errorf("GetWindowPlacement: %w", e)
	}
	style, _, e := getStyle.Call(hwnd, gwlStyle)
	if style == 0 {
		return fmt.Errorf("GetWindowLong(style): %w", e)
	}
	// A shown GLFW top-level window has a nonzero style before and after the
	// change (WS_VISIBLE / WS_CLIP*); a zero previous style means failure here.
	if old, _, e := setStyle.Call(hwnd, gwlStyle, style&^windowDecorations); old == 0 {
		return fmt.Errorf("SetWindowLong(style): %w", e)
	}
	b.saved, b.decorations = saved, style&windowDecorations
	if ok, _, e := setPosition.Call(hwnd, 0, uintptr(bounds.left), uintptr(bounds.top),
		uintptr(bounds.right-bounds.left), uintptr(bounds.bottom-bounds.top),
		frameChanged|keepZOrder|noActivate); ok == 0 {
		if restoreErr := b.restore(hwnd); restoreErr != nil {
			return fmt.Errorf("SetWindowPos: %w (restore: %v)", e, restoreErr)
		}
		return fmt.Errorf("SetWindowPos: %w", e)
	}
	return nil
}

func (b *Borderless) restore(hwnd uintptr) error {
	style, _, e := getStyle.Call(hwnd, gwlStyle)
	if style == 0 {
		return fmt.Errorf("GetWindowLong(style): %w", e)
	}
	if old, _, e := setStyle.Call(hwnd, gwlStyle, style|b.decorations); old == 0 {
		return fmt.Errorf("restore window style: %w", e)
	}
	if ok, _, e := setPlacement.Call(hwnd, uintptr(unsafe.Pointer(&b.saved))); ok == 0 {
		return fmt.Errorf("SetWindowPlacement: %w", e)
	}
	if ok, _, e := setPosition.Call(hwnd, 0, 0, 0, 0, 0, frameChanged|keepZOrder|noActivate|keepSizePosition); ok == 0 {
		return fmt.Errorf("restore window frame: %w", e)
	}
	*b = Borderless{}
	return nil
}
