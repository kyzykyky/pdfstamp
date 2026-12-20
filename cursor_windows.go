//go:build windows

package main

import (
	"image"
	"runtime"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	getWindowDPIContext = user32.NewProc("GetWindowDpiAwarenessContext")
	setThreadDPIContext = user32.NewProc("SetThreadDpiAwarenessContext")
	getCursor           = user32.NewProc("GetCursorPos")
	toClient            = user32.NewProc("ScreenToClient")
)

// A captured Windows mouse may supply stale motion between the press and
// release. Use the current cursor in our own client area for the preview.
// Do not sample when idle, during touch input or for the final drop event.
func (u *UI) trackWindow(ev any) {
	if view, ok := ev.(app.Win32ViewEvent); ok {
		u.mousePosition = nil
		u.stopDrops()
		if !view.Valid() {
			return
		}
		u.win.Run(func() { u.attachDrops(view.HWND) })
		u.mousePosition = func() (image.Point, bool) {
			// Gio sets DPI awareness on its Win32 thread. The Go frame handler
			// can run on a different thread, where Windows virtualizes positions.
			// Match the window before converting screen to physical client pixels.
			if getWindowDPIContext.Find() != nil || setThreadDPIContext.Find() != nil {
				return image.Point{}, false
			}
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			ctx, _, _ := getWindowDPIContext.Call(view.HWND)
			prev, _, _ := setThreadDPIContext.Call(ctx)
			if prev == 0 {
				return image.Point{}, false
			}
			defer setThreadDPIContext.Call(prev)
			var p struct{ X, Y int32 }
			if ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
				return image.Point{}, false
			}
			if ok, _, _ := toClient.Call(view.HWND, uintptr(unsafe.Pointer(&p))); ok == 0 {
				return image.Point{}, false
			}
			return image.Pt(int(p.X), int(p.Y)), true
		}
	}
}
