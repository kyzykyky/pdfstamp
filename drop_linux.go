//go:build linux && cgo

package main

/*
#cgo pkg-config: wayland-client x11
#include <stdint.h>
void pdfstampX11(uintptr_t window,int stop);
void pdfstampWayland(void *display,void *surface);
*/
import "C"

import (
	"io"
	"net/url"
	"os"
	"strings"
	"sync/atomic"

	"gioui.org/app"
)

var linuxDropTarget atomic.Pointer[UI]

func (u *UI) trackWindow(ev any) {
	switch v := ev.(type) {
	case app.X11ViewEvent:
		waylandActive = false
		u.stopDrops()
		if !v.Valid() {
			return
		}
		stop, signal, err := os.Pipe()
		if err != nil {
			return
		}
		linuxDropTarget.Store(u)
		u.detachDrop = func() { linuxDropTarget.Store(nil); signal.Close() }
		go func() { defer stop.Close(); C.pdfstampX11(C.uintptr_t(v.Window), C.int(stop.Fd())) }()
	case app.WaylandViewEvent:
		waylandActive = true
		linuxDropTarget.Store(nil)
		if !v.Valid() {
			return
		}
		linuxDropTarget.Store(u)
		u.win.Run(func() { C.pdfstampWayland(v.Display, v.Surface) })
	}
}

func dropURIs(data string) {
	u := linuxDropTarget.Load()
	if u == nil {
		return
	}
	u.queueDrop(uriPath(data))
}
func uriPath(data string) string {
	var path string
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		uri, err := url.Parse(line)
		if err != nil || uri.Scheme != "file" || (uri.Host != "" && uri.Host != "localhost") || !strings.HasPrefix(uri.Path, "/") || path != "" {
			return ""
		}
		path = uri.Path
	}
	return path
}

//export pdfstampURIs
func pdfstampURIs(data *C.char, size C.int) { dropURIs(C.GoStringN(data, size)) }

//export pdfstampReadFD
func pdfstampReadFD(fd C.int) {
	f := os.NewFile(uintptr(fd), "drop")
	go func() {
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 65537))
		if err == nil && len(data) <= 65536 {
			dropURIs(string(data))
		} else {
			dropURIs("")
		}
	}()
}
