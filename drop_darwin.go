//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework AppKit
#include <stdint.h>
void pdfstampListen(uintptr_t view);
*/
import "C"

import (
	"gioui.org/app"
	"sync/atomic"
)

var macDropTarget atomic.Pointer[UI]

func (u *UI) trackWindow(ev any) {
	if v, ok := ev.(app.AppKitViewEvent); ok {
		macDropTarget.Store(nil)
		if v.Valid() {
			macDropTarget.Store(u)
			u.win.Run(func() { C.pdfstampListen(C.uintptr_t(v.View)) })
		}
	}
}

//export pdfstampDrop
func pdfstampDrop(path *C.char) {
	if u := macDropTarget.Load(); u != nil {
		u.queueDrop(C.GoString(path))
	}
}
