package main

import (
	"fmt"
	"gioui.org/io/key"
	"gioui.org/widget"
	"math"
)

type properties struct {
	fields    [5]widget.Editor
	last      Placement
	valid     bool
	editing   *widget.Editor
	base      Placement
	recorded  bool
	ink       [2]sliderState
	tuning    bool
	filters   [3]sliderState
	adjusting bool
	filtering bool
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
	p.ink[0].Value = float32(v.Dirt) / 100
	p.ink[1].Value = float32(v.Blur) / 100
	for i, val := range v.filters.levels() {
		p.filters[i].Value = val
	}
	p.adjusting, p.filtering = false, false
	p.editing = nil
	p.last = v
	p.valid = true
}
func (p *properties) change(d *Document, i int, n float64) {
	v := d.current()
	if p.editing != &p.fields[i] {
		p.base = *v
		p.editing = &p.fields[i]
		p.recorded = false
	}
	// Recompute from the original geometry. Typing an intermediate number
	// near the edge of a page must not permanently move the object.
	next := p.base
	switch i {
	case 0:
		next.W = math.Round(n*1000) / 1000 * pt
	case 1:
		next.Angle = n
	case 2:
		next.Opacity = n / 100
	case 3:
		next.Pos.X = n * pt
	case 4:
		next.Pos.Y = n * pt
	}
	size, _ := d.size(d.Page)
	next.fit(size)
	if next != *v {
		if !p.recorded {
			before := d.copyState()
			*v = next
			d.record(before)
			p.recorded = true
		} else {
			*v = next
		}
		p.last = next
	}
}

func (u *UI) inspector(s surface) {
	d := u.doc
	v := d.current()
	p := &u.props
	s.box(0, 0, s.w, s.h, 0, white)
	s.label(16, 10, 200, 33, 17, tr.properties, ink, true)
	if v == nil {
		p.valid = false
		p.tuning = false
		u.pagePanel.layout(s)
		return
	}
	if s.button("showObjects", 124, 10, 93, 32, tr.objects, nil, light) {
		d.Selected = -1
		s.Execute(key.FocusCmd{})
		return
	}
	s.label(16, 45, 96, 28, 14, v.Name, blue, true)
	label := tr.processing
	if p.tuning {
		label = tr.back
	}
	if s.button("tuneCopy", 112, 44, 105, 31, label, nil, sel(p.tuning)) {
		p.tuning = !p.tuning
		s.Execute(key.FocusCmd{})
		s.ui.wake()
	}
	if !p.valid || p.last != *v || (p.editing != nil && !s.Focused(p.editing)) {
		p.sync(*v)
	}
	if p.tuning && v.source != nil {
		p.tune(s, v)
		return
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
	for i, l := range []string{tr.width, tr.angle, tr.opacity, tr.centerX, tr.centerY} {
		y := 83 + float64(i)*45
		s.label(13, y, 90, 32, 12, l, muted, false)
		ed := &p.fields[i]
		old := ed.Text()
		s.input(100, y, 65, 32, ed, "", false)
		if ed.Text() != old {
			if n, err := number(ed.Text()); err == nil {
				p.change(d, i, n)
				u.wake()
			} else if p.editing != ed {
				p.editing = ed
				p.base = *v
				p.recorded = false
			}
		}
		if s.button(fmt.Sprintf("dec%d", i), 168, y, 24, 32, "", iMinus, light) {
			idx = i
			delta = -step[i]
		}
		if s.button(fmt.Sprintf("inc%d", i), 194, y, 24, 32, "", iAdd, light) {
			idx = i
			delta = step[i]
		}
	}
	if idx >= 0 || enter {
		if idx >= 0 {
			n, err := number(p.fields[idx].Text())
			if err != nil {
				u.notice(tr.invalidProperties)
			} else {
				p.editing = nil
				p.change(d, idx, n+delta)
			}
		} else if p.editing != nil {
			if _, err := number(p.editing.Text()); err != nil {
				u.notice(tr.invalidProperties)
			}
		}
		p.sync(*v)
		s.Execute(key.FocusCmd{})
		u.wake()
	}
	gap := 0.0
	if s.h < 582 {
		gap = 54
	}
	s.label(14, 311+gap, 114, 34, 13, tr.moveToPage, muted, false)
	n := d.Page
	if s.button("movePrev", 122, 311+gap, 31, 32, "", iPrev, enabled(light, d.Page > 0)) {
		n--
	}
	s.mid(154, 311+gap, 31, 32, 13, fmt.Sprint(d.Page+1), ink, true)
	if s.button("moveNext", 186, 311+gap, 31, 32, "", iNext, enabled(light, d.Page+1 < d.PDF.NumPages())) {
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
	if s.button("front", 14, 356+gap, 98, 33, tr.bringForward, iFront, light) {
		d.layer(true)
	}
	if s.button("back", 118, 356+gap, 98, 33, tr.sendBack, iBack, light) {
		d.layer(false)
	}
	if s.button("duplicate", 14, 398+gap, 202, 33, tr.duplicate, iCopy, light) {
		u.duplicate(*v)
	}
	if s.button("delete", 14, 439+gap, 202, 33, tr.removeFromPage, iDelete, alert) {
		d.del()
	}

	top := 484.0
	if gap > 0 {
		top = 301
	}
	p.effects(s, top)
}
func (p *properties) effects(s surface, y float64) {
	d := s.ui.doc
	v := d.current()
	if v == nil || *v != p.last {
		return
	}
	for i, label := range []string{tr.dirt, tr.blur} {
		slider := &p.ink[i]
		if s.h < 582 {
			x := 14 + float64(i)*105
			s.label(x, y, 100, 22, 11, label, muted, true)
			s.slider(x, y+19, 97, slider)
		} else {
			yy := y + float64(i)*47
			s.label(14, yy, 146, 22, 13, label, muted, true)
			s.slider(14, yy+20, 202, slider)
			s.mid(165, yy, 52, 22, 13, fmt.Sprintf("%.0f%%", slider.Value*100), blue, true)
		}
	}
	a, b := int(p.ink[0].Value*100+.5), int(p.ink[1].Value*100+.5)
	if a != v.Dirt || b != v.Blur {
		var before snapshot
		if !p.adjusting {
			before = d.copyState()
		}
		v.Dirt, v.Blur = a, b
		if !p.adjusting {
			d.record(before)
		}
		p.last = *v
		p.adjusting = true
		s.ui.wake()
	}
	if !p.ink[0].Dragging() && !p.ink[1].Dragging() {
		p.adjusting = false
	}
}

// Edit only this placement. All filter gestures have one undo entry each.
func (p *properties) tune(s surface, v *Placement) {
	d := s.ui.doc
	s.mid(10, 84, 210, 26, 13, tr.thisCopy, blue, true)
	f := filterPanel{&p.filters[0], &p.filters[1], &p.filters[2], &p.ink[0], &p.ink[1]}
	tone := v.filters.Tone
	f.layout(s, 14, 119, 202, 52, &tone, "copy")
	opt, dirt, blur := f.values(tone)
	if opt != v.filters || dirt != v.Dirt || blur != v.Blur {
		var before snapshot
		if !p.filtering {
			before = d.copyState()
		}
		v.filters, v.Dirt, v.Blur = opt, dirt, blur
		if !p.filtering {
			d.record(before)
		}
		p.last = *v
		p.filtering = true
	}
	if !f.dragging() {
		p.filtering = false
	}
}
