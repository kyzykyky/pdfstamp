package main

import (
	"os"
	"path/filepath"
	"strings"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

const (
	documentFormats = "pdf xlsx xls"
	imageFormats    = "jpg jpeg png bmp tiff tif webp"
	captionHeight   = 34
)

func (u *UI) stopDrops() {
	if u.detachDrop != nil {
		u.detachDrop()
		u.detachDrop = nil
	}
}

// OS callbacks must not manipulate the document or block the window thread.
func (u *UI) queueDrop(path string) {
	select {
	case u.drops <- path:
		u.wake()
	default:
	}
}

func (u *UI) receiveFile(path string) {
	if u.startupErr != nil || u.closing != closeIdle || u.prompt != nil {
		return
	}
	if u.orderMenu != 0 || u.confirmCloseLayout || u.libraryMenu || u.insertion != nil || u.pastePanel != nil || u.edit != nil || u.tour != nil || u.picker != nil || u.importing != nil || u.showKeys || u.view.mode != "" || u.dragAsset != nil {
		u.message("PDF Stamp", tr.dropBusy)
		return
	}
	if path == "" {
		u.message("PDF Stamp", tr.dropOne)
		return
	}
	doc := allowedFile(path, strings.Fields(documentFormats))
	if !doc && !allowedFile(path, strings.Fields(imageFormats)) {
		u.message("PDF Stamp", tr.dropInvalid)
		return
	}
	path, err := filepath.Abs(path)
	if u.fail(err) {
		return
	}
	info, err := os.Stat(path)
	if u.fail(err) {
		return
	}
	if !info.Mode().IsRegular() {
		u.message("PDF Stamp", tr.dropInvalid)
		return
	}
	u.lastDir = filepath.Dir(path)
	if doc {
		u.open(path)
	} else {
		u.loadPhoto(path)
	}
}

func (u *UI) windowFrame(s surface) {
	select {
	case path := <-u.drops:
		u.receiveFile(path)
		if len(u.drops) > 0 {
			u.wake()
		}
	default:
	}
	if u.config.Decorated || u.config.Mode == app.Fullscreen {
		u.frame(s)
		return
	}
	body, t := s.at(0, captionHeight, s.w, s.h-captionHeight)
	body.Constraints.Max.Y = s.Constraints.Max.Y - s.px(captionHeight)
	body.Constraints.Min = body.Constraints.Max
	area := clip.Rect{Max: body.Constraints.Max}.Push(s.Ops)
	u.frame(body)
	area.Pop()
	t.Pop()
	if action := u.caption(s); action != 0 {
		u.after = func() { u.win.Perform(action) }
	}
}

func (u *UI) caption(s surface) system.Action {
	const w = 46
	s.box(0, 0, s.w, captionHeight, 0, rgb(0x0e2033))
	move := clip.Rect(s.rect(0, 0, s.w-3*w, captionHeight)).Push(s.Ops)
	system.ActionInputOp(system.ActionMove).Add(s.Ops)
	move.Pop()
	title := "PDF Stamp   " + appVersion
	if u.doc != nil {
		title = filepath.Base(u.doc.Path) + "   ·   " + title
		if u.unsaved() {
			title = "•   " + title
		}
	}
	s.mid(3*w, 0, s.w-6*w, captionHeight, 12, title, rgb(0xc9daeb), false)
	toggle := system.ActionMaximize
	if u.config.Mode == app.Maximized {
		toggle = system.ActionUnmaximize
	}
	for i, a := range []system.Action{system.ActionMinimize, toggle, system.ActionClose} {
		x := s.w - float64(3-i)*w
		id := "caption" + a.String()
		b := u.buttons[id]
		if b == nil {
			b = &widget.Clickable{}
			u.buttons[id] = b
		}
		g, t := s.at(x, 0, w, captionHeight)
		hit := b.Clicked(g.ctx)
		b.Layout(g.ctx, func(gtx ctx) layout.Dimensions {
			if b.Hovered() || b.Pressed() {
				c := rgb(0x284159)
				if a == system.ActionClose {
					c = danger
				}
				g.box(0, 0, w, captionHeight, 0, c)
			}
			switch a {
			case system.ActionMinimize:
				g.box(18, 17, 10, 1, 0, white)
			case system.ActionMaximize:
				g.border(18, 12, 10, 10, 1, white)
			case system.ActionUnmaximize:
				g.border(19, 11, 9, 9, 1, white)
				g.box(17, 13, 10, 9, 0, rgb(0x0e2033))
				g.border(17, 14, 9, 9, 1, white)
			case system.ActionClose:
				g.ico(15, 9, 16, iClose, white)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		t.Pop()
		if hit {
			return a
		}
	}
	return 0
}
