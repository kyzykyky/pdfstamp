//go:build windows

package main

import (
	"image"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var (
	user32    = windows.NewLazySystemDLL("user32.dll")
	getCursor = user32.NewProc("GetCursorPos")
	toClient  = user32.NewProc("ScreenToClient")
)

// A captured Windows mouse may supply stale motion between the press and
// release. Use the current cursor in our own client area for the preview.
// Do not sample when idle, during touch input or for the final drop event.
func (u *UI) trackWindow(ev any) {
	if view, ok := ev.(app.Win32ViewEvent); ok {
		u.mousePosition = nil
		if !view.Valid() {
			return
		}
		u.mousePosition = func() (image.Point, bool) {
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
