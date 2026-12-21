package main

import (
	"fmt"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
	"image"
)

type row struct {
	thumb         paint.ImageOp
	pressed, drag bool
	start         point
}

func (u *UI) library(s surface) {
	s.box(0, 0, s.w, s.h, 0, white)
	count := len(u.assets)
	if u.showLayouts {
		count = len(u.layouts)
	}
	s.label(16, 8, 140, 34, 18, tr.library, ink, true)
	s.box(163, 13, 40, 24, 12, mild)
	s.mid(163, 13, 40, 24, 12, fmt.Sprint(count), muted, true)
	if s.button("libraryMenu", 210, 8, 32, 34, "", iMore, ghost) {
		u.libraryMenu = true
	}
	images := s.button("imagesTab", 16, 50, 116, 33, tr.imagesTab, nil, sel(!u.showLayouts))
	layouts := s.button("layoutsTab", 136, 50, 106, 33, tr.layoutsTab, nil, sel(u.showLayouts))
	if images || layouts {
		s.Execute(key.FocusCmd{})
		u.showLayouts = layouts
		if layouts {
			u.refreshLayouts()
		}
	}
	if u.showLayouts {
		u.layoutRows(s)
		return
	}
	if s.button("addAsset", 16, 98, 226, 40, tr.addImage, iAdd, primary) {
		u.after = u.addPhoto
	}
	query := u.search.Text()
	s.input(16, 150, 226, 37, &u.search, tr.searchHint, true)
	if query != u.search.Text() {
		u.resetScroll()
	}
	top := u.orderBar(s)
	items := filter(u.assets, u.search.Text(), u.imageOrder, s.Now)
	if len(items) == 0 {
		if len(u.assets) == 0 {
			y := min(308, s.h-160)
			s.circle(129, y, 30, mild)
			s.ico(114, y-15, 30, iPic, muted)
			s.mid(6, y+40, 246, 26, 14, tr.noImages, ink, true)
			s.mid(6, y+70, 246, 22, 12, tr.addStampHint, muted, false)
			s.mid(6, y+89, 246, 22, 12, tr.addSignatureHint, muted, false)
		} else {
			s.mid(4, top+4, 250, 32, 14, tr.noMatches, muted, false)
		}
	} else {
		g, t := s.at(0, top, s.w, s.h-top-43)
		material.List(u.theme, &u.list).Layout(g.ctx, len(items), func(gtx ctx, i int) layout.Dimensions {
			z := g
			z.ctx = gtx
			z.w = float64(gtx.Constraints.Max.X) / s.dp
			z.offset.Y += (i-u.list.Position.First)*z.px(86) - u.list.Position.Offset
			u.assetRow(z, items[i])
			return layout.Dimensions{Size: z.pt(z.w, 86)}
		})
		t.Pop()
	}
	s.box(15, s.h-42, 228, 1, 0, edge)
	s.mid(6, s.h-36, 246, 29, 12, tr.dragHint, muted, false)
}
func (u *UI) databaseMenu(s surface) {
	defer clip.Rect{Max: s.Constraints.Max}.Push(s.Ops).Pop()
	event.Op(s.Ops, &u.libraryMenu)
	pointer.CursorDefault.Add(s.Ops)
	s.tourPanel(12, 108, 234, 94)
	for {
		raw, ok := s.Event(pointer.Filter{Target: &u.libraryMenu, Kinds: pointer.Press})
		if !ok {
			break
		}
		v := s.pointerAt(raw.(pointer.Event))
		if v.X < 12 || v.X > 246 || v.Y < 108 || v.Y > 202 {
			u.libraryMenu = false
			u.wake()
		}
	}
	if pressed(s, key.NameEscape, 0) {
		u.libraryMenu = false
		u.wake()
	}
	if s.button("backup", 20, 157, 218, 37, tr.exportLibrary, iSave, enabled(light, len(u.assets) > 0)) {
		u.libraryMenu = false
		u.after = func() {
			u.chooseSave(tr.archiveFilename, "pdfstamp", func(path string) {
				if !u.fail(u.lib.backup(path)) {
					u.notice(tr.backupSaved)
				}
			})
		}
	}
	if s.button("restore", 20, 116, 218, 37, tr.importLibrary, iImport, light) {
		u.libraryMenu = false
		u.after = func() {
			u.pick(tr.importTitle, "pdfstamp", "", func(path string) {
				u.ask(tr.confirmImport, tr.importLibrary, func() {
					result, e := u.lib.restore(path)
					if u.fail(e) || (result.added > 0 && u.fail(u.reload())) {
						return
					}
					u.notice(fmt.Sprintf(tr.importSummary, result.added, result.skipped))
				})
			})
		}
	}
}
func (u *UI) assetRow(s surface, a Asset) {
	r := u.rows[a.ID]
	if r == nil {
		return
	}
	style := mild
	if p := u.doc.current(); p != nil && a.ID == p.ID {
		style = tint
	}
	s.box(12, 1, s.w-24, 77, 10, style)
	s.box(18, 8, 61, 62, 7, white)
	s.contain(r.thumb, 21, 12, 55, 54)
	s.label(88, 10, s.w-138, 27, 13, a.Name, ink, true)
	label := fmt.Sprintf(tr.imageWidth, a.Width)
	if u.imageOrder.sort == newestFirst || u.imageOrder.sort == oldestFirst || u.imageOrder.period != allDates {
		label += "  ·  " + time.Unix(0, a.Created).Format("02.01.06")
	} else if a.Used != 0 {
		label += time.Unix(0, a.Used).Format(tr.lastUsedDate)
	}
	s.label(88, 38, s.w-135, 23, 12, label, muted, false)
	if s.button("ed"+a.ID, s.w-47, 20, 31, 36, "", iEdit, ghost) {
		u.after = func() { u.editAsset(a) }
	}
	box := clip.Rect(s.rect(12, 0, s.w-61, 78)).Push(s.Ops)
	event.Op(s.Ops, r)
	pointer.CursorPointer.Add(s.Ops)
	box.Pop()
	for {
		ev, ok := s.Event(pointer.Filter{Target: r, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		v := s.pointerAt(e)
		windowPos := v.add(logicalPoint(s.offset, s.dp))
		switch e.Kind {
		case pointer.Press:
			r.pressed = true
			r.start = v
			s.Execute(key.FocusCmd{})
		case pointer.Drag:
			if !r.pressed || u.doc == nil {
				continue
			}
			if !r.drag && v.X-r.start.X > 5 {
				s.Execute(pointer.GrabCmd{Tag: r, ID: e.PointerID})
				r.drag = true
			}
			if r.drag {
				u.dragAsset = &a
				u.dragPoint = windowPos
			}
		case pointer.Release:
			if r.pressed {
				if r.drag {
					dest := windowPos.sub(logicalPoint(u.view.windowOffset, s.dp))
					at := u.view.local(dest)
					if u.view.contains(at) {
						u.after = func() { u.insert(a, &at) }
					}
				} else if v.sub(r.start).len() < 6 {
					if u.doc == nil {
						u.notice(tr.openFirst)
					} else {
						u.after = func() { u.insertion = &insertPopover{asset: a, y: windowPos.Y} }
					}
				}
			}
			r.pressed = false
			r.drag = false
			u.dragAsset = nil
			u.wake()
		case pointer.Cancel:
			if r.drag {
				u.dragAsset = nil
			}
			r.pressed = false
			r.drag = false
		}
	}
}
func logicalPoint(pos image.Point, dp float64) point {
	return point{float64(pos.X) / dp, float64(pos.Y) / dp}
}
func (u *UI) addPhoto() {
	u.pick(tr.chooseImage, imageFormats, "", u.loadPhoto)
}
func (u *UI) loadPhoto(path string) {
	im, e := readImage(path)
	if u.fail(e) {
		return
	}
	name := filepath.Base(path)
	u.edit = newPhoto(Asset{Name: strings.TrimSuffix(name, filepath.Ext(name)), Width: 40}, im)
}
func (u *UI) editAsset(a Asset) {
	source, e := u.lib.source(a, nil)
	if !u.fail(e) {
		u.edit = newPhoto(a, source.src)
	}
}
