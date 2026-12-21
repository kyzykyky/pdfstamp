package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var (
	shellDrop      = windows.NewLazySystemDLL("shell32.dll")
	acceptFiles    = shellDrop.NewProc("DragAcceptFiles")
	queryFile      = shellDrop.NewProc("DragQueryFileW")
	finishDrop     = shellDrop.NewProc("DragFinish")
	controls       = windows.NewLazySystemDLL("comctl32.dll")
	subclass       = controls.NewProc("SetWindowSubclass")
	removeSubclass = controls.NewProc("RemoveWindowSubclass")
	nextProc       = controls.NewProc("DefSubclassProc")
)

func readDrop(h uintptr) string {
	defer finishDrop.Call(h)
	return droppedPath(h)
}
func droppedPath(h uintptr) string {
	count, _, _ := queryFile.Call(h, 0xffffffff, 0, 0)
	if count != 1 {
		return ""
	}
	n, _, _ := queryFile.Call(h, 0, 0, 0)
	if n == 0 || n > 32767 {
		return ""
	}
	buf := make([]uint16, n+1)
	queryFile.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

// Register on the thread that owns Gio's HWND. Forward all unrelated messages.
func (u *UI) attachDrops(hwnd uintptr) {
	var callback uintptr
	callback = windows.NewCallback(func(h, msg, wp, lp, id, data uintptr) uintptr {
		switch msg {
		case 0x0233: // WM_DROPFILES
			u.queueDrop(readDrop(wp))
			return 0
		case 0x0082: // WM_NCDESTROY
			removeSubclass.Call(h, callback, id)
		}
		r, _, _ := nextProc.Call(h, msg, wp, lp)
		return r
	})
	if ok, _, _ := subclass.Call(hwnd, callback, 1, 0); ok != 0 {
		acceptFiles.Call(hwnd, 1)
	}
}
