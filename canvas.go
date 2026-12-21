package main

import (
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"math"
)

type viewport struct {
	page                      int
	paper                     paint.ImageOp
	size, origin, pan, center point
	scale, zoom, renderScale  float64
	mode                      string
	before                    snapshot
	start, initialPan         point
	held                      pointer.ID
	grip                      point // page-space offset from the selected centre to the grabbed point
	windowOffset              image.Point
}

func (v *viewport) local(p point) point { return p.sub(v.origin).mul(1 / v.scale) }
func (v *viewport) contains(p point) bool {
	return p.X >= 0 && p.Y >= 0 && p.X <= v.size.X && p.Y <= v.size.Y
}
func (v *viewport) calculate(s surface) {
	v.center = point{s.w / 2, s.h / 2}
	v.scale = min((s.w-54)/v.size.X, (s.h-48)/v.size.Y) * v.zoom
	area := v.size.mul(v.scale / 2)
	dx, dy := max(0, area.X-v.center.X+32), max(0, area.Y-v.center.Y+32)
	v.pan.X = clamp(v.pan.X, -dx, dx)
	v.pan.Y = clamp(v.pan.Y, -dy, dy)
	v.origin = v.center.sub(area).add(v.pan)
}
func (v *viewport) magnify(k float64, focus point) {
	z := clamp(v.zoom*k, 0.4, 6)
	f := focus.sub(v.center)
	v.pan = f.add(v.pan.sub(f).mul(z / v.zoom))
	v.zoom = z
}
func (u *UI) canvas(s surface) {
	d, v := u.doc, &u.view
	s.box(0, 0, s.w, 52, 0, mild)
	if s.button("prev", 12, 9, 34, 34, "", iPrev, enabled(ghost, d.Page > 0)) {
		u.goPage(d.Page - 1)
	}
	s.mid(48, 9, 82, 34, 14, fmt.Sprintf("%d   /   %d", d.Page+1, d.PDF.NumPages()), ink, true)
	if s.button("next", 132, 9, 34, 34, "", iNext, enabled(ghost, d.Page < d.PDF.NumPages()-1)) {
		u.goPage(d.Page + 1)
	}
	x := s.w - 256
	if s.button("out", x, 9, 34, 34, "", iMinus, ghost) {
		v.magnify(.8, v.center)
	}
	if s.button("zoom", x+35, 9, 68, 34, fmt.Sprintf("%.0f%%", v.zoom*100), nil, ghost) {
		v.zoom = 1
		v.pan = point{}
	}
	if s.button("in", x+104, 9, 34, 34, "", iAdd, ghost) {
		v.magnify(1.25, v.center)
	}
	if s.button("fit", s.w-100, 9, 40, 34, "", iFit, ghost) {
		v.zoom = 1
		v.pan = point{}
	}
	if s.button("closeLayout", s.w-54, 9, 40, 34, "", iClose, ghost) {
		s.Execute(key.FocusCmd{})
		u.confirmCloseLayout = true
	}
	g, t := s.at(0, 52, s.w, s.h-52)
	defer t.Pop()
	defer clip.Rect{Max: g.Constraints.Max}.Push(s.Ops).Pop()
	if v.page != d.Page {
		size, e := d.size(d.Page)
		if e != nil {
			g.mid(8, 100, g.w-16, 45, 14, e.Error(), danger, false)
			return
		}
		v.size = size
		v.page = d.Page
		v.paper = paint.ImageOp{}
		v.renderScale = 0
		v.pan = point{}
		v.mode = ""
	}
	v.calculate(g)
	v.windowOffset = g.offset
	event.Op(g.Ops, v)
	u.handleCanvas(g)
	v.calculate(g)
	target := min(v.scale*s.dp, 4096/max(v.size.X, v.size.Y), math.Sqrt(10500000/(v.size.X*v.size.Y)))
	if v.renderScale == 0 || v.renderScale < target*.91 {
		k := max(1.4, target*1.16)
		im, e := d.render(d.Page, k)
		if e != nil {
			g.mid(8, 90, g.w-16, 60, 14, fmt.Sprintf(tr.previewError, e), danger, false)
			return
		}
		v.paper = paint.NewImageOp(im)
		v.renderScale = k
	}
	a, b := v.origin, v.size.mul(v.scale)
	g.box(a.X-2, a.Y+2, b.X+4, b.Y+3, 2, rgb(0xcfd8e3))
	g.box(a.X, a.Y, b.X, b.Y, 0, white)
	g.image(v.paper, a.X, a.Y, b.X, b.Y)
	// Keep only active variants, never every intermediate slider position.
	if len(u.pics) > len(d.Items) {
		live := make(map[inkKey]paint.ImageOp)
		for _, item := range d.Items {
			if pic, ok := u.pics[item.inkKey()]; ok {
				live[item.inkKey()] = pic
			}
		}
		u.pics = live
	}
	for _, p := range d.Items {
		if p.Page == d.Page {
			u.drawItem(g, p, false)
		}
	}
	if amount := d.dirt[d.Page]; amount > 0 {
		u.pagePanel.drawNoise(g, a, b, amount)
	}
	if p := d.current(); p != nil {
		u.drawItem(g, *p, true)
	}
}
func (u *UI) drawItem(s surface, p Placement, selection bool) {
	v := &u.view
	at := v.origin.add(p.Pos.mul(v.scale))
	sz := p.size().mul(v.scale)
	if selection && s.ui.spot != nil {
		s.tourPlacement(at, p, v.scale)
	}
	tr := f32.AffineId().Rotate(f32.Point{}, float32(p.Angle*rad)).Offset(f32.Pt(float32(at.X*s.dp), float32(at.Y*s.dp)))
	defer op.Affine(tr).Push(s.Ops).Pop()
	x, y := sz.X*.5, sz.Y*.5
	if !selection {
		key := p.inkKey()
		pic, ok := u.pics[key]
		if !ok {
			pic = paint.NewImageOp(key.render())
			u.pics[key] = pic
		}
		if p.Opacity < 1 {
			defer paint.PushOpacity(s.Ops, float32(p.Opacity)).Pop()
		}
		s.image(pic, -x, -y, sz.X, sz.Y)
		return
	}
	s.border(-x, -y, sz.X, sz.Y, 0, blue)
	s.box(-.6, -y-22, 1.2, 22, 0, blue)
	for _, j := range []float64{-y, y} {
		for _, i := range []float64{-x, x} {
			s.circle(i, j, 5, blue)
			s.circle(i, j, 3.4, white)
		}
	}
	s.circle(0, -y-24, 8, white)
	s.circle(0, -y-24, 6, blue)
	s.circle(0, -y-24, 2.5, white)
}
func (u *UI) hit(at point) (int, string) {
	d, v := u.doc, &u.view
	if p := d.current(); p != nil {
		z := at.sub(p.Pos).rot(-p.Angle).mul(v.scale)
		half := p.size().mul(v.scale / 2)
		if z.sub(point{0, -half.Y - 24}).len() < 12 {
			return d.Selected, "rotate"
		}
		if (point{math.Abs(z.X), math.Abs(z.Y)}).sub(half).len() < 9 {
			return d.Selected, "resize"
		}
	}
	for i := len(d.Items) - 1; i >= 0; i-- {
		p := d.Items[i]
		if p.Page != d.Page {
			continue
		}
		z := at.sub(p.Pos).rot(-p.Angle)
		r := p.size().mul(.5)
		if math.Abs(z.X) <= r.X && math.Abs(z.Y) <= r.Y {
			return i, "move"
		}
	}
	return -1, "pan"
}
func (s surface) pointerAt(e pointer.Event) point {
	if e.Kind == pointer.Drag && e.Source == pointer.Mouse && s.ui.mousePosition != nil {
		if pos, ok := s.ui.mousePosition(); ok {
			local := pos.Sub(s.offset)
			return point{float64(local.X) / s.dp, float64(local.Y) / s.dp}
		}
	}
	return point{float64(e.Position.X) / s.dp, float64(e.Position.Y) / s.dp}
}

func (u *UI) handleCanvas(s surface) {
	d, v := u.doc, &u.view
	for {
		ev, ok := s.Event(pointer.Filter{Target: v, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll | pointer.Move, ScrollY: pointer.ScrollRange{Min: -10000, Max: 10000}, ScrollX: pointer.ScrollRange{Min: -10000, Max: 10000}})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		if v.mode != "" && e.Kind != pointer.Cancel && (e.PointerID != v.held || e.Kind == pointer.Scroll || e.Kind == pointer.Press) {
			continue
		}
		pos := s.pointerAt(e)
		at := v.local(pos)
		switch e.Kind {
		case pointer.Scroll:
			if e.Modifiers.Contain(key.ModShortcut) || v.zoom <= 1 && e.Scroll.Y < 0 {
				v.magnify(math.Exp(-clamp(float64(e.Scroll.Y)/s.dp*.005, -.3, .3)), pos)
			} else {
				v.pan = v.pan.sub(point{float64(e.Scroll.X), float64(e.Scroll.Y)}.mul(1 / s.dp))
			}
			v.calculate(s)
		case pointer.Press:
			s.Execute(key.FocusCmd{})
			s.Execute(pointer.GrabCmd{Tag: v, ID: e.PointerID})
			d.Selected, v.mode = u.hit(at)
			v.before = d.copyState()
			v.held = e.PointerID
			if p := d.current(); p != nil {
				v.grip = at.sub(p.Pos)
			}
			v.start = pos
			v.initialPan = v.pan
		case pointer.Drag, pointer.Release:
			if v.mode == "" {
				continue
			}
			if v.mode == "pan" {
				v.pan = v.initialPan.add(pos.sub(v.start))
			} else if p := d.current(); p != nil && d.Selected < len(v.before.Items) {
				origin := v.before.Items[d.Selected]
				from, to := v.grip, at.sub(origin.Pos)
				*p = origin
				switch v.mode {
				case "move":
					p.Pos = at.sub(v.grip)
				case "resize":
					p.W = origin.W * to.len() / max(.01, from.len())
				case "rotate":
					p.Angle += (math.Atan2(to.Y, to.X) - math.Atan2(from.Y, from.X)) / rad
					if e.Modifiers.Contain(key.ModShift) {
						p.Angle = math.Round(p.Angle/15) * 15
					}
				}
				p.fit(v.size)
			}
			if e.Kind == pointer.Release {
				d.record(v.before)
				v.mode = ""
				v.before = snapshot{}
			}
		case pointer.Cancel:
			if v.mode != "" {
				d.snapshot = v.before
				v.mode = ""
				v.before = snapshot{}
			}
		case pointer.Move:
			_, mode := u.hit(at)
			if mode != "pan" {
				pointer.CursorPointer.Add(s.Ops)
			}
		}
	}
	if v.mode != "" {
		pointer.CursorGrabbing.Add(s.Ops)
	}
}
