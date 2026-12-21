//go:build darwin && cgo

package main

/*
#include <stdlib.h>
#include <stdint.h>
uint64_t pdfstampClipVersion(void);
int pdfstampClipboard(void **out,int *size,int limit);
*/
import "C"

import (
	"errors"
	"unsafe"
)

func (u *UI) clipVersion() uint64 {
	if u.win == nil {
		return 0
	}
	var n uint64
	u.win.Run(func() { n = uint64(C.pdfstampClipVersion()) })
	return n
}

func (u *UI) readClip() (c clipContent, err error) {
	u.win.Run(func() {
		var ptr unsafe.Pointer
		var size C.int
		kind := C.pdfstampClipboard(&ptr, &size, clipLimit)
		if ptr != nil {
			defer C.free(ptr)
		}
		switch kind {
		case 1:
			c.path = C.GoStringN((*C.char)(ptr), size)
		case 2:
			c.data = C.GoBytes(ptr, size)
		case -1:
			err = errors.New(tr.dropOne)
		case -2:
			err = errors.New(tr.imageTooLarge)
		default:
			err = errors.New(tr.clipEmpty)
		}
	})
	return
}
