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
	"github.com/sqweek/dialog"
	"image"
)

type row struct {
	thumb         paint.ImageOp
	pressed, drag bool
	start         point
}

func (u *UI) library(s surface) {
	s.box(0, 0, s.w, s.h, 0, white)
	s.label(18, 14, 180, 34, 18, "Библиотека", ink, true)
	s.box(197, 19, 42, 24, 12, mild)
	s.mid(197, 19, 42, 24, 12, fmt.Sprint(len(u.assets)), muted, true)
	if s.button("addAsset", 16, 60, 226, 40, "Добавить изображение", iAdd, primary) {
		u.after = u.addPhoto
	}
	s.input(16, 112, 226, 37, &u.search, "Поиск по названию", true)
	s.ico(18, 164, 18, iSort, muted)
	if s.button("order", 44, 157, 194, 32, []string{"Сначала недавние", "По названию", "По дате добавления", "По частоте"}[u.order], nil, light) {
		u.order = (u.order + 1) % 4
		u.list.Position = layout.Position{}
	}
	items := filter(u.assets, u.search.Text(), u.order)
	if len(items) == 0 {
		if len(u.assets) == 0 {
			y := min(275, s.h-224)
			s.circle(129, y, 30, mild)
			s.ico(114, y-15, 30, iPic, muted)
			s.mid(6, y+40, 246, 26, 14, "Нет изображений", ink, true)
			s.mid(6, y+70, 246, 22, 12, "Добавьте фото печати", muted, false)
			s.mid(6, y+89, 246, 22, 12, "или скан подписи", muted, false)
		} else {
			s.mid(4, 244, 250, 32, 14, "Ничего не найдено", muted, false)
		}
	} else {
		g, t := s.at(0, 202, s.w, s.h-294)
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
	s.box(15, s.h-90, 228, 1, 0, edge)
	s.mid(6, s.h-85, 246, 29, 12, "Нажмите или перетащите на лист", muted, false)
	if s.button("backup", 15, s.h-49, 112, 34, "Экспорт", iSave, enabled(light, len(u.assets) > 0)) {
		u.after = func() {
			path, e := chooseSave("Библиотека.pdfstamp", "pdfstamp")
			if u.fail(e) {
				return
			}
			if !u.fail(u.lib.backup(path)) {
				u.notice("Библиотека сохранена без шифрования")
			}
		}
	}
	if s.button("restore", 133, s.h-49, 110, 34, "Импорт", iImport, light) {
		u.after = func() {
			path, e := dialog.File().Filter("PDF Stamp", "pdfstamp").Load()
			if u.fail(e) || !confirm("Добавить новые изображения из архива? Повторяющиеся печати и подписи будут пропущены.") {
				return
			}
			result, e := u.lib.restore(path)
			if u.fail(e) || (result.added > 0 && u.fail(u.reload())) {
				return
			}
			u.notice(fmt.Sprintf("Новых изображений — %d. Пропущено дубликатов — %d.", result.added, result.skipped))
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
	label := fmt.Sprintf("%.1f мм", a.Width)
	if a.Used != 0 {
		label += time.Unix(0, a.Used).Format("  ·  02.01")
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
					u.after = func() { u.insert(a, nil) }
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
	path, e := dialog.File().Title("Выберите изображение").Filter("Изображения", "jpg", "jpeg", "png", "bmp", "tiff", "tif", "webp").Load()
	if u.fail(e) {
		return
	}
	im, e := readImage(path)
	if u.fail(e) {
		return
	}
	name := filepath.Base(path)
	u.edit = newPhoto(Asset{Name: strings.TrimSuffix(name, filepath.Ext(name)), Width: 40}, im)
}
func (u *UI) editAsset(a Asset) {
	im, e := u.lib.load(a.ID)
	if !u.fail(e) {
		u.edit = newPhoto(a, im)
	}
}
