package main

import (
	"gioui.org/io/key"
	"gioui.org/io/system"
)

type closeState uint8

const (
	closeIdle closeState = iota
	closePending
	closeApproved
)

// Abort the native close until the user explicitly discards the changes.
// ActionClose generates another ClosingEvent on Windows.
func (u *UI) requestClose() bool {
	if u.closing == closeIdle && u.doc.pendingLayout() && u.lib.autosave && u.doc.session.failed {
		u.closing = closePending
		return true
	}
	if u.closing == closeIdle && !u.flushLayout() {
		u.wake()
		return true
	}
	if u.closing == closeApproved || (u.closing == closeIdle && !u.unsaved() && u.edit == nil) {
		return false
	}
	u.closing = closePending
	return true
}

func (u *UI) closePanel(s surface) {
	defer s.shade(&u.closing).Pop()
	x, y := (s.w-500)/2, (s.h-190)/2
	s.tourPanel(x, y, 500, 190)
	s.label(x+26, y+16, 410, 40, 21, tr.unsavedChanges, ink, true)
	s.label(x+26, y+60, 448, 32, 15, tr.confirmClose, muted, false)
	dismiss := s.button("closeDismiss", x+448, y+16, 36, 36, "", iClose, light)
	discard := s.button("closeDiscard", x+76, y+124, 210, 40, tr.discardExit, nil, alert)
	cancel := s.button("closeCancel", x+298, y+124, 176, 40, tr.keepEditing, nil, primary)
	if u.closing != closePending {
		return
	}
	if pressed(s, key.NameEscape, 0) || dismiss || cancel {
		u.closing = closeIdle
		u.wake()
	} else if discard {
		u.closing = closeApproved
		if u.win != nil {
			u.after = func() { u.win.Perform(system.ActionClose) }
		}
	}
}
