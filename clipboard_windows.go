package main

import (
	"errors"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	clipKernel   = windows.NewLazySystemDLL("kernel32.dll")
	clipLock     = clipKernel.NewProc("GlobalLock")
	clipUnlock   = clipKernel.NewProc("GlobalUnlock")
	clipSize     = clipKernel.NewProc("GlobalSize")
	clipCopy     = clipKernel.NewProc("RtlMoveMemory")
	clipOpen     = user32.NewProc("OpenClipboard")
	clipClose    = user32.NewProc("CloseClipboard")
	clipGet      = user32.NewProc("GetClipboardData")
	clipSeq      = user32.NewProc("GetClipboardSequenceNumber")
	clipRegister = user32.NewProc("RegisterClipboardFormatW")
)

func (u *UI) clipVersion() uint64 {
	if u.win == nil {
		return 0
	}
	seq, _, _ := clipSeq.Call()
	return uint64(seq)
}

func (u *UI) readClip() (clipContent, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := 0; ; i++ {
		if ok, _, _ := clipOpen.Call(0); ok != 0 {
			break
		}
		if i == 4 {
			return clipContent{}, errors.New(tr.clipBusy)
		}
		time.Sleep(time.Millisecond * 8)
	}
	defer clipClose.Call()
	// CF_HDROP belongs to the clipboard. Unlike WM_DROPFILES it must not be freed.
	if h, _, _ := clipGet.Call(15); h != 0 {
		path := droppedPath(h)
		if path == "" {
			return clipContent{}, errors.New(tr.dropOne)
		}
		return clipContent{path: path}, nil
	}
	name, _ := windows.UTF16PtrFromString("PNG")
	png, _, _ := clipRegister.Call(uintptr(unsafe.Pointer(name)))
	for _, fmt := range []uintptr{png, 17, 8} { // PNG, CF_DIBV5, CF_DIB
		if fmt == 0 {
			continue
		}
		h, _, _ := clipGet.Call(fmt)
		if h == 0 {
			continue
		}
		n, _, _ := clipSize.Call(h)
		if n > clipLimit {
			return clipContent{}, errors.New(tr.imageTooLarge)
		}
		if n == 0 {
			continue
		}
		addr, _, _ := clipLock.Call(h)
		if addr == 0 {
			continue
		}
		data := make([]byte, n)
		clipCopy.Call(uintptr(unsafe.Pointer(&data[0])), addr, n)
		clipUnlock.Call(h)
		return clipContent{data: data, dib: fmt != png}, nil
	}
	return clipContent{}, errors.New(tr.clipEmpty)
}
