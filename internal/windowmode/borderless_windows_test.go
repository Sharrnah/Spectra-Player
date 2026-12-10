package windowmode

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestBorderlessCurrentMonitorAndRestore(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, name := range []string{"normal", "maximized"} {
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			class, _ := windows.UTF16PtrFromString("STATIC")
			// This is an ordinary top-level window, not a game display/mode switch.
			hwnd, _, e := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0,
				windowDecorations|0x10000000|0x02000000, 80, 90, 400, 280, 0, 0, 0, 0)
			if hwnd == 0 {
				t.Fatal(e)
			}
			defer user32.NewProc("DestroyWindow").Call(hwnd)
			if name == "maximized" {
				user32.NewProc("ShowWindow").Call(hwnd, 3)
			}
			getRect := func(proc string) rect {
				t.Helper()
				var r rect
				if ok, _, e := user32.NewProc(proc).Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
					t.Fatal(e)
				}
				return r
			}
			normalPosition := func() rect {
				t.Helper()
				var p placement
				p.length = uint32(unsafe.Sizeof(p))
				if ok, _, e := getPlacement.Call(hwnd, uintptr(unsafe.Pointer(&p))); ok == 0 {
					t.Fatal(e)
				}
				return p.normal
			}
			before, norm := getRect("GetWindowRect"), normalPosition()
			style, _, _ := getStyle.Call(hwnd, gwlStyle)
			bounds, err := monitorBounds(hwnd)
			if err != nil {
				t.Fatal(err)
			}
			var b Borderless
			for i := 0; i < 2; i++ {
				if err := b.Set(hwnd, true); err != nil {
					t.Fatal(err)
				}
			}
			if got, _, _ := getStyle.Call(hwnd, gwlStyle); got&windowDecorations != 0 {
				t.Fatalf("window decorations remain: %#x", got)
			}
			if actual := getRect("GetWindowRect"); actual != bounds {
				t.Fatalf("outer bounds got %v want %v", actual, bounds)
			}
			if client := getRect("GetClientRect"); client != (rect{0, 0, bounds.right - bounds.left, bounds.bottom - bounds.top}) {
				t.Fatalf("client does not cover monitor: %v vs %v", client, bounds)
			}
			for i := 0; i < 2; i++ {
				if err := b.Set(hwnd, false); err != nil {
					t.Fatal(err)
				}
			}
			if actual, _, _ := getStyle.Call(hwnd, gwlStyle); actual != style {
				t.Fatalf("styles not restored: got %#x want %#x", actual, style)
			}
			if actual := getRect("GetWindowRect"); actual != before || normalPosition() != norm || Maximized(hwnd) != (name == "maximized") {
				t.Fatalf("lost previous placement: got %v/%v want %v/%v", actual, normalPosition(), before, norm)
			}
		})
	}
}
