package main

import (
	"fmt"
	"gioui.org/io/key"
	"gioui.org/widget"
	"math"
)

type properties struct {
	fields [5]widget.Editor
	last   Placement
	valid  bool
}

func (p *properties) typing(s surface) bool {
	for i := range p.fields {
		if s.Focused(&p.fields[i]) {
			return true
		}
	}
	return false
}
func (p *properties) sync(v Placement) {
	vals := []float64{v.W / pt, v.Angle, v.Opacity * 100, v.Pos.X / pt, v.Pos.Y / pt}
	for i, val := range vals {
		ed := &p.fields[i]
		ed.Filter = "0123456789.,-"
		ed.MaxLen = 8
		ed.SetText(fmt.Sprintf("%.1f", val))
	}
	p.last = v
	p.valid = true
}
func (u *UI) inspector(s surface) {
	d := u.doc
	v := d.current()
	p := &u.props
	s.box(0, 0, s.w, s.h, 0, white)
	s.label(16, 10, 200, 33, 17, "Свойства", ink, true)
	if v == nil {
		p.valid = false
		sz, _ := d.size(d.Page)
		s.label(16, 64, 202, 26, 13, "Размер листа", muted, false)
		s.label(16, 90, 202, 30, 16, fmt.Sprintf("%.1f × %.1f мм", sz.X/pt, sz.Y/pt), ink, true)
		s.box(16, 142, 198, 1, 0, edge)
		lines := []string{"Выберите объект на листе", "или добавьте изображение", "из библиотеки.", "", "Углы меняют размер.", "Верхний маркер вращает.", "", "Для точного поворота", "удерживайте Shift."}
		for i, l := range lines {
			s.label(16, 165+float64(i)*22, 202, 21, 13, l, muted, false)
		}
		return
	}
	s.label(16, 45, 201, 24, 14, v.Name, blue, true)
	if !p.valid || p.last != *v {
		p.sync(*v)
	}
	step := []float64{1, 1, 5, .5, .5}
	enter := false
	if p.typing(s) {
		for _, k := range []key.Name{key.NameReturn, key.NameEnter} {
			if raw, ok := s.Event(key.Filter{Name: k}); ok && raw.(key.Event).State == key.Press {
				enter = true
			}
		}
	}
	idx := -1
	delta := 0.0
	for i, l := range []string{"Ширина, мм", "Угол, °", "Видимость, %", "Центр X, мм", "Центр Y, мм"} {
		y := 83 + float64(i)*45
		s.label(13, y, 90, 32, 12, l, muted, false)
		s.input(100, y, 65, 32, &p.fields[i], "", false)
		if s.button(fmt.Sprintf("dec%d", i), 168, y, 24, 32, "", iMinus, light) {
			idx = i
			delta = -step[i]
		}
		if s.button(fmt.Sprintf("inc%d", i), 194, y, 24, 32, "", iAdd, light) {
			idx = i
			delta = step[i]
		}
	}
	if s.button("apply", 14, 311, 202, 34, "Применить", iCheck, chosen) || idx >= 0 || enter {
		vals := [5]float64{}
		for i := range vals {
			n, err := number(p.fields[i].Text())
			if err != nil {
				u.notice("Проверьте значения свойств")
				return
			}
			vals[i] = n
			if i == idx {
				vals[i] += delta
			}
		}
		before := d.copyState()
		if idx < 0 || idx == 0 {
			v.W = math.Round(vals[0]*1000) / 1000 * pt
		}
		if idx < 0 || idx == 1 {
			v.Angle = vals[1]
		}
		if idx < 0 || idx == 2 {
			v.Opacity = vals[2] / 100
		}
		if idx < 0 || idx == 3 {
			v.Pos.X = vals[3] * pt
		}
		if idx < 0 || idx == 4 {
			v.Pos.Y = vals[4] * pt
		}
		size, _ := d.size(d.Page)
		v.fit(size)
		d.record(before)
		p.sync(*v)
		s.Execute(key.FocusCmd{})
		u.wake()
	}
	s.label(14, 355, 114, 34, 13, "На страницу", muted, false)
	n := d.Page
	if s.button("movePrev", 122, 355, 31, 32, "", iPrev, enabled(light, d.Page > 0)) {
		n--
	}
	s.mid(154, 355, 31, 32, 13, fmt.Sprint(d.Page+1), ink, true)
	if s.button("moveNext", 186, 355, 31, 32, "", iNext, enabled(light, d.Page+1 < d.PDF.NumPages())) {
		n++
	}
	if n != d.Page {
		if z, err := d.size(n); err == nil {
			before := d.copyState()
			d.Page = n
			v.Page = n
			v.fit(z)
			d.record(before)
		}
	}
	if s.button("front", 14, 400, 98, 33, "Выше", iFront, light) {
		d.layer(true)
	}
	if s.button("back", 118, 400, 98, 33, "Ниже", iBack, light) {
		d.layer(false)
	}
	if s.button("duplicate", 14, 442, 202, 33, "Дублировать", iCopy, light) {
		u.duplicate(*v)
	}
	if s.button("delete", 14, 483, 202, 33, "Убрать с листа", iDelete, alert) {
		d.del()
	}
}
