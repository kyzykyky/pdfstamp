package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"
	bolt "go.etcd.io/bbolt"
)

func (u *UI) switchDocument(open func()) {
	if !u.flushLayout() {
		return
	}
	if u.unsaved() {
		u.ask(tr.confirmOpen, tr.openFile, open)
		return
	}
	open()
}

func (u *UI) refreshLayouts() {
	list, err := u.lib.layouts()
	if !u.fail(err) {
		u.layouts = list
	}
}

func (u *UI) openLayout(id string) {
	u.switchDocument(func() {
		if u.doc == nil || u.doc.session.id != id {
			d, err := u.lib.loadLayout(id)
			if u.fail(err) {
				return
			}
			u.setDoc(d)
			if d.signed {
				u.message("PDF Stamp", tr.signedPDF)
			}
		}
		u.showLayouts = false
		u.notice(tr.layoutOpened)
	})
}
func (u *UI) removeLayout(info layoutInfo) {
	u.ask(fmt.Sprintf(tr.confirmLayout, filepath.Base(info.Path)), tr.deleteLayout, func() {
		if u.fail(u.lib.layoutsDB(true, func(tx *bolt.Tx) error { return tx.DeleteBucket([]byte(info.ID)) })) {
			return
		}
		if u.doc != nil && u.doc.session.id == info.ID {
			u.setDoc(nil)

		}
		u.refreshLayouts()
	})
}
func (u *UI) layoutRows(s surface) {
	if s.button("layoutAdd", 16, 98, 226, 40, tr.openFile, iOpen, primary) {
		u.after = func() { u.open("") }
	}
	query := u.layoutSearch.Text()
	s.input(16, 150, 226, 37, &u.layoutSearch, tr.searchHint, true)
	if u.layoutSearch.Text() != query {
		u.layoutList.Position = layout.Position{}
	}
	top := u.orderBar(s)
	rows := filter(u.layouts, u.layoutSearch.Text(), u.layoutOrder, s.Now)
	if len(rows) == 0 {
		if len(u.layouts) == 0 {
			s.circle(129, 309, 30, mild)
			s.ico(114, 294, 30, iPDF, muted)
			s.mid(8, 350, 242, 26, 14, tr.noLayouts, ink, true)
			s.mid(8, 376, 242, 24, 13, tr.layoutHint, muted, false)
		} else {
			s.mid(8, top+4, 242, 30, 14, tr.noMatches, muted, false)
		}
	}
	u.layoutFooter(s)
	u.layoutList.Axis = layout.Vertical
	g, t := s.at(0, top, 258, s.h-top-62)
	defer t.Pop()
	material.List(u.theme, &u.layoutList).Layout(g.ctx, len(rows), func(gtx ctx, i int) layout.Dimensions {
		z := g
		z.ctx = gtx
		info := rows[i]
		name := filepath.Base(info.Path)
		style := light
		if u.doc != nil && u.doc.session.id == info.ID {
			style = chosen
		}
		if z.button("layout"+info.ID, 14, 0, 226, 71, " ", nil, style) {
			u.after = func() { u.openLayout(info.ID) }
		}

		z.ico(24, 12, 19, iPDF, blue)
		z.label(49, 6, 184, 27, 14, name, ink, true)
		z.label(25, 33, 204, 17, 12, fmt.Sprintf(tr.layoutDetails, info.Pages, info.Count), muted, false)
		date := info.Updated
		if u.layoutOrder.sort == newestFirst || u.layoutOrder.sort == oldestFirst || u.layoutOrder.period != allDates {
			date = info.Created
		}
		z.label(25, 50, 204, 18, 11, time.Unix(0, date).Format("02.01.2006   15:04"), muted, false)
		if z.button("source"+info.ID, 14, 74, 187, 32, tr.saveSource, iSave, light) {
			u.after = func() {
				u.chooseSave(name, strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), "."), func(out string) {
					if sameFile(info.Path, out) {
						u.message(tr.errorTitle, tr.protectOriginal)
						return
					}
					if !u.fail(u.lib.original(info.ID, out)) {
						u.notice(fmt.Sprintf(tr.saved, out))
					}
				})
			}
		}
		if z.button("deleteLayout"+info.ID, 206, 74, 34, 32, "", iDelete, ghost) {
			u.after = func() { u.removeLayout(info) }
		}
		return layout.Dimensions{Size: z.pt(244, 119)}
	})
}
