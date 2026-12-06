//go:build windows && cgo

package mediacontrol

import (
	"os"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

func TestWindowsWideMetadata(t *testing.T) {
	got := wide("N\x00ä🎵")
	want := []uint16{'N', 'ä', 0xD83C, 0xDFB5, 0}
	if !slices.Equal(got, want) {
		t.Errorf("wide metadata: %x, want %x", got, want)
	}
}

func TestMissingNativeWindow(t *testing.T) {
	if c, err := Open(nil); c != nil || err == nil {
		t.Fatalf("expected a missing-window error: %v / %v", c, err)
	}
}

type smokeWindow struct {
	fyne.Window
	hwnd uintptr
}

func (w smokeWindow) RunNative(f func(any)) { f(driver.WindowsWindowContext{HWND: w.hwnd}) }

func TestWindowsNativeSession(t *testing.T) {
	if os.Getenv("SPECTRA_TEST_SMTC") == "" {
		t.Skip("set SPECTRA_TEST_SMTC=1 in an interactive Windows session")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := syscall.NewLazyDLL("user32.dll")
	class, _ := syscall.UTF16PtrFromString("STATIC")
	title, _ := syscall.UTF16PtrFromString("Spectra SMTC smoke test")
	const windowStyle = 0x10cf0000 // WS_VISIBLE | WS_OVERLAPPEDWINDOW
	hwnd, _, winErr := user32.NewProc("CreateWindowExW").Call(0,
		uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		windowStyle, 20, 20, 300, 160, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("cannot create smoke window: %v", winErr)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	ctrl, err := Open(smokeWindow{hwnd: hwnd})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Close()
	active := State{Title: "Nächte 🎵", Artist: "Spectra Test", Album: "Smoke Test",
		Status: Playing, CanPlay: true, CanPause: true, CanNext: true, CanPrevious: true}
	for _, s := range []State{active, active, {Title: active.Title, Status: Paused, CanPlay: true}, {Status: Closed}} {
		if err := ctrl.Update(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, at := range []time.Duration{3 * time.Second, 17 * time.Second} {
		if err := ctrl.UpdateTimeline(Timeline{Track: "smoke", Position: at, Duration: 40 * time.Second}); err != nil {
			t.Fatal(err)
		}
	}
	ctrl.Close()
}
