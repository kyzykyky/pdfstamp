//go:build linux && cgo

package main

/*
#cgo pkg-config: xfixes
#include <stdlib.h>
int pdfstampReceive(int fd);
int pdfstampReadX(unsigned char **out,int *size,int limit);
*/
import "C"

import (
	"errors"
	"io"
	"os"
	"sync/atomic"
	"time"
	"unsafe"
)

var waylandActive bool
var selectionRevision atomic.Uint64

//export pdfstampClipboardChanged
func pdfstampClipboardChanged()   { selectionRevision.Add(1) }
func (u *UI) clipVersion() uint64 { return selectionRevision.Load() }

func linuxContent(kind C.int, b []byte) (clipContent, error) {
	if len(b) > clipLimit {
		return clipContent{}, errors.New(tr.imageTooLarge)
	}
	if kind == 1 {
		path := uriPath(string(b))
		if path == "" {
			return clipContent{}, errors.New(tr.dropOne)
		}
		return clipContent{path: path}, nil
	}
	if kind == 2 {
		return clipContent{data: b}, nil
	}
	return clipContent{}, errors.New(tr.clipEmpty)
}
func (u *UI) readClip() (clipContent, error) {
	if !waylandActive {
		return clipContent{read: func() (clipContent, error) {
			var ptr *C.uchar
			var n C.int
			kind := C.pdfstampReadX(&ptr, &n, clipLimit)
			defer C.free(unsafe.Pointer(ptr))
			return linuxContent(kind, C.GoBytes(unsafe.Pointer(ptr), n))
		}}, nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return clipContent{}, err
	}
	var kind C.int
	u.win.Run(func() { kind = C.pdfstampReceive(C.int(w.Fd())) })
	w.Close()
	return clipContent{read: func() (clipContent, error) {
		defer r.Close()
		r.SetReadDeadline(time.Now().Add(5 * time.Second))
		data, err := io.ReadAll(io.LimitReader(r, clipLimit+1))
		if err != nil {
			return clipContent{}, err
		}
		return linuxContent(kind, data)
	}}, nil
}
