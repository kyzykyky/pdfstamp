package main

import (
	"fmt"
	"path/filepath"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
)

type insertPopover struct {
	asset Asset
	y     float64
}

func (p *insertPopover) layout(s surface) {
	u := s.ui
	x, y := 258., clamp(p.y-logicalPoint(s.offset, s.dp).Y-57, 72, s.h-158)
	defer s.popoverArea(p).Pop()
	s.tourPanel(x, y, 284, 122)
	if row := u.rows[p.asset.ID]; row != nil {
		s.contain(row.thumb, x+14, y+12, 46, 46)
	}
	s.label(x+72, y+11, 195, 23, 15, p.asset.Name, ink, true)
	s.label(x+72, y+34, 195, 23, 13, fmt.Sprintf(tr.insertOn, u.doc.Page+1), muted, false)
	cancel := s.button("cancelInsert", x+14, y+70, 119, 37, tr.cancel, iClose, light)
	ok := s.button("confirmInsert", x+141, y+70, 129, 37, tr.insertAction, iCheck, primary)
	cancel = s.outsidePopover(p, x, y, 284, 122) || cancel
	if cancel || pressed(s, key.NameEscape, 0) {
		u.insertion = nil
		u.wake()
	} else if ok || pressed(s, key.NameReturn, 0) || pressed(s, key.NameEnter, 0) {
		u.insertion = nil
		u.after = func() { u.insert(p.asset, nil) }
		u.wake()
	}
}

func (s surface) popoverArea(tag any) clip.Stack {
	area := clip.Rect{Max: s.Constraints.Max}.Push(s.Ops)
	event.Op(s.Ops, tag)
	pointer.CursorDefault.Add(s.Ops)
	return area
}
func (s surface) outsidePopover(tag any, x, y, w, h float64) bool {
	outside := false
	for {
		raw, found := s.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
		if !found {
			return outside
		}
		pt := s.pointerAt(raw.(pointer.Event))
		if pt.X < x || pt.X > x+w || pt.Y < y || pt.Y > y+h {
			outside = true
		}
	}
}
func (u *UI) closeLayoutPopover(s surface) {
	const w, h = 268., 122.
	x, y := s.w-230-14-w, 112.
	tag := &u.confirmCloseLayout
	defer s.popoverArea(tag).Pop()
	s.tourPanel(x, y, w, h)
	s.label(x+16, y+10, w-32, 26, 16, tr.closeLayout, ink, true)
	detail := filepath.Base(u.doc.Path)
	if u.unsaved() && (u.doc.session.id == "" || !u.lib.autosave) {
		detail = tr.discardLayout
	}
	s.label(x+16, y+36, w-32, 22, 13, detail, muted, false)
	cancel := s.button("layoutNo", x+14, y+70, 116, 37, tr.no, iClose, light)
	accept := s.button("layoutYes", x+138, y+70, 116, 37, tr.yes, iCheck, primary)
	if s.outsidePopover(tag, x, y, w, h) || cancel || pressed(s, key.NameEscape, 0) {
		u.confirmCloseLayout = false
		u.wake()
	} else if accept || pressed(s, key.NameReturn, 0) || pressed(s, key.NameEnter, 0) {
		u.confirmCloseLayout = false
		u.after = func() {
			if u.flushLayout() {
				u.setDoc(nil)
			}
		}
		u.wake()
	}
}
