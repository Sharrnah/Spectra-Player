package windowmode

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestMaximizeUsesNativeStateAndRestoresWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const (
		wsOverlappedWindow = 0x00cf0000
		wsExToolWindow     = 0x00000080
		wsExNoActivate     = 0x08000000
	)
	class, _ := windows.UTF16PtrFromString("STATIC")
	create := user32.NewProc("CreateWindowExW")
	destroy := user32.NewProc("DestroyWindow")
	getRect := user32.NewProc("GetWindowRect")
	hwnd, _, winErr := create.Call(wsExToolWindow|wsExNoActivate, uintptr(unsafe.Pointer(class)), 0,
		wsOverlappedWindow, 100, 120, 640, 380, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(winErr)
	}
	defer destroy.Call(hwnd)
	frame := func() [4]int32 {
		t.Helper()
		var rect [4]int32
		if ok, _, err := getRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
			t.Fatal(err)
		}
		return rect
	}
	before := frame()
	if err := SetMaximized(hwnd, true); err != nil {
		t.Fatal(err)
	}
	if !Maximized(hwnd) || frame() == before {
		t.Fatal("Windows did not maximize its window")
	}
	if err := SetMaximized(hwnd, false); err != nil {
		t.Fatal(err)
	}
	if Maximized(hwnd) || frame() != before {
		t.Fatalf("Windows did not restore its window: got %v, want %v", frame(), before)
	}
}
