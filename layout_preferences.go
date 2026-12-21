package main

import (
	"fmt"
	"gioui.org/layout"
	bolt "go.etcd.io/bbolt"
	"os"
)

func (u *UI) toggleAutosave() {
	l := u.lib
	on := !l.autosave
	value := "off"
	if on {
		value = "on"
	}
	if u.fail(l.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(preferences).Put(autosaveKey, []byte(value))
	})) {
		return
	}
	l.autosave = on
	if !on {
		u.notice(tr.autosaveOff)
		return
	}
	if u.doc != nil && u.doc.session.deferredID != "" {
		u.startLayout(u.doc)
		return
	}
	if u.flushLayout() {
		u.notice(tr.layoutSaved)
	}
}

func (u *UI) layoutFooter(s surface) {
	y := s.h - 48
	s.box(14, y-11, 230, 1, 0, edge)
	if s.button("layoutAutosave", 10, y, 182, 36, " ", nil, ghost) {
		u.toggleAutosave()
	}
	color, knob := muted, 27.
	if u.lib.autosave {
		color, knob = blue, 45
	}
	s.box(16, y+7, 40, 22, 11, color)
	s.circle(knob, y+18, 8, white)
	s.label(65, y, 126, 36, 13, tr.layoutLocal, ink, true)
	if s.button("clearLayouts", 204, y, 38, 36, "", iDelete, enabled(alert, len(u.layouts) > 0)) {
		u.after = u.confirmClearLayouts
	}
}

func (u *UI) confirmClearLayouts() {
	count := len(u.layouts)
	if count == 0 {
		return
	}
	body := fmt.Sprintf(tr.clearLayoutsBody, count)
	active := u.doc != nil && u.doc.session.id != ""
	if active {
		body += " " + tr.clearActive
	}
	u.ask(body, tr.clearLayouts, func() {
		// layouts.db is used only inside short transactions. Removing the closed
		// store also releases space occupied by previously deleted documents.
		if u.fail(os.Remove(u.lib.layoutsPath())) {
			return
		}
		if active {
			u.setDoc(nil)
		}
		u.layouts = nil
		u.layoutSearch.SetText("")
		u.layoutOrder.period = allDates
		u.layoutList.Position = layout.Position{}
		u.notice(fmt.Sprintf(tr.clearedLayouts, count))
	})
	u.prompt.title = tr.clearLayoutsTitle
	u.prompt.destructive = true
}
