package main

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

const (
	tourCardWidth  = 336
	tourCardHeight = 220
)

type tourSpot struct {
	id         string
	step       tourStep
	origin     image.Point
	x, y, w, h float64
	cursor     point
}

// Read positions from the same layout that paints the controls, including
// nested surfaces, DPI rounding, window insets and the live canvas transform.
func (s surface) tourTarget(id string, x, y, w, h float64) {
	if r := s.ui.spot; r != nil && r.id == id {
		offset := logicalPoint(s.offset.Sub(r.origin), s.dp)
		r.x, r.y, r.w, r.h = offset.X+x, offset.Y+y, w, h
	}
}

func (s surface) tourPlacement(center point, p Placement, scale float64) {
	r := s.ui.spot
	half := p.extent().mul(scale / 2)
	top := point{0, -p.size().Y*scale/2 - 24}.rot(p.Angle)
	y0 := min(-half.Y-6, top.Y-10)
	s.tourTarget("placement", center.X-half.X-7, center.Y+y0, 2*half.X+14, half.Y+7-y0)
	r.cursor = logicalPoint(s.offset.Sub(r.origin), s.dp).add(center)
	if r.step == showRotate && p.Angle != 0 {
		r.cursor = r.cursor.add(top)
	} else if r.step == showResize {
		r.cursor = r.cursor.add(half)
	}
}

func (s surface) tourText(x, y, w, h, size float64, str string) {
	g, t := s.at(x, y, w, h)
	defer t.Pop()
	g.Constraints.Min.Y = 0
	l := material.Label(s.ui.theme, unit.Sp(size), str)
	l.LineHeight = unit.Sp(size + 5)
	l.LineHeightScale = 1
	l.Color = rgb(0x405770)
	l.Layout(g.ctx)
}

func (s surface) tourPanel(x, y, w, h float64) {
	s.box(x-4, y+3, w+8, h+6, 19, col{R: 6, G: 20, B: 45, A: 28})
	s.box(x, y+3, w, h, 16, col{R: 6, G: 20, B: 45, A: 50})
	s.box(x, y, w, h, 16, white)
}

func (s surface) tourMask(r *tourSpot) {
	// Block hits on everything behind the modal, including editors and lists.
	defer clip.Rect{Max: s.Constraints.Max}.Push(s.Ops).Pop()
	event.Op(s.Ops, s.ui.tour)
	pointer.CursorDefault.Add(s.Ops)
	shade := col{R: 9, G: 23, B: 43, A: 183}
	if r == nil || r.w == 0 {
		s.box(0, 0, s.w, s.h, 0, shade)
		return
	}
	x, y := max(0, r.x-6), max(0, r.y-6)
	x1, y1 := min(s.w, r.x+r.w+6), min(s.h, r.y+r.h+6)
	s.box(0, 0, s.w, y, 0, shade)
	s.box(0, y1, s.w, s.h-y1, 0, shade)
	s.box(0, y, x, y1-y, 0, shade)
	s.box(x1, y, s.w-x1, y1-y, 0, shade)
	// Two rings keep the target visible on both paper and the dark toolbar.
	for i, c := range []col{white, mint} {
		extra := float64(i) * 2
		bounds := s.rect(x-extra, y-extra, x1-x+2*extra, y1-y+2*extra)
		path := clip.UniformRRect(bounds, s.px(9+extra)).Path(s.Ops)
		paint.FillShape(s.Ops, c, clip.Stroke{Path: path, Width: float32((2 + extra/2) * s.dp)}.Op())
	}
	if r.id == "placement" {
		p := r.cursor
		s.circle(p.X, p.Y, 13, col{R: 38, G: 94, B: 215, A: 65})
		s.circle(p.X, p.Y, 6, blue)
		s.circle(p.X, p.Y, 3, white)
		s.ico(p.X-8, p.Y-1, 27, iTouch, dark)
	}
}

func (t *tutorial) cardPosition(s surface) point {
	r := t.scene.spot
	x := r.x + r.w + 22
	y := r.y + (r.h-tourCardHeight)/2
	switch {
	case r.id == "placement":
		// Anchor outside the whole drag path so the card stays still while
		// the image moves, even on large displays.
		v := &t.scene.view
		center := logicalPoint(v.windowOffset.Sub(s.offset), s.dp).X + v.center.X
		x = center + t.signature.asset.Width*pt*v.scale/2 + 38
		if t.step == showRotate {
			x = center - t.stamp.asset.Width*pt*v.scale/2 - 38 - tourCardWidth
		}
		y = s.h*.62 - tourCardHeight/2
	case t.step == showSave:
		x, y = s.w-tourCardWidth-20, r.y+r.h+24
	case t.scene.edit != nil:
		x = s.w - 346 - tourCardWidth
	}
	return point{clamp(x, 16, s.w-tourCardWidth-16), clamp(y, 16, s.h-tourCardHeight-88)}
}

func (t *tutorial) layout(s surface) {
	u := s.ui
	background := s
	background.ctx = s.Disabled()
	var forward, back, exit bool
	for {
		e, ok := s.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow}, key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			break
		}
		k := e.(key.Event)
		if k.State != key.Press {
			continue
		}
		switch k.Name {
		case key.NameEscape:
			exit = true
		case key.NameLeftArrow:
			back = true
		default:
			forward = true
		}
	}
	if t.step == invitation {
		u.workspace(background)
		s.tourMask(nil)
		x, y := (s.w-526)/2, (s.h-318)/2
		s.tourPanel(x, y, 526, 318)
		s.box(x+28, y+26, 48, 48, 14, tint)
		s.ico(x+38, y+36, 28, iSchool, blue)
		s.label(x+92, y+25, 385, 49, 22, tr.tourTitle, ink, true)
		s.tourText(x+30, y+94, 466, 90, 15, tr.tourIntro)
		s.ico(x+30, y+182, 18, iCheck, green)
		s.label(x+55, y+176, 445, 30, 13, tr.tourPrivacy, green, true)
		s.label(x+30, y+204, 466, 24, 13, tr.tourReplay, muted, false)
		s.box(x+30, y+240, 466, 1, 0, edge)
		exit = s.button("skipTour", x+30, y+256, 145, 42, tr.tourSkip, nil, light) || exit
		forward = s.button("startTour", x+315, y+256, 181, 42, tr.tourStart, iNext, primary) || forward
	} else {
		v := t.scene
		v.spot.origin = s.offset
		background.ui = v
		if t.animate(s.Now) {
			s.Execute(op.InvalidateCmd{At: s.Now.Add(time.Second / 60)})
		}
		v.workspace(background)
		s.tourMask(v.spot)
		pos := t.cardPosition(s)
		x, y := pos.X, pos.Y
		s.tourPanel(x, y, tourCardWidth, tourCardHeight)
		s.label(x+20, y+10, 263, 30, 13, fmt.Sprintf(tr.tourStep, t.step, showSave), blue, true)
		exit = s.button("closeTour", x+292, y+8, 34, 32, "", iClose, ghost) || exit
		s.box(x+20, y+46, 296, 4, 2, mild)
		s.box(x+20, y+46, 296*float64(t.step)/float64(showSave), 4, 2, blue)
		title, body := lessons[t.step].title, lessons[t.step].description
		next := tr.tourNext
		if t.step == showSave {
			next = tr.tourFinish
			if t.saved {
				title, body = tr.tourSavedTitle, tr.tourSavedBody
			}
			r := v.spot
			save := s.button("exampleSave", r.x, r.y, r.w, r.h, tr.savePDF, iSave, accent)
			if s.button("cardSave", x+20, y+168, 164, 36, tr.savePDF, iSave, chosen) || save {
				u.after = u.saveExample
			}
		}
		s.label(x+20, y+57, 296, 30, 19, title, ink, true)
		s.tourText(x+20, y+87, 296, 78, 14, body)
		forward = s.button("cardNext", x+196, y+168, 120, 36, next, iNext, primary) || forward

		// These positions are independent of the active target and step.
		cx, bottom := s.w/2, s.h-72
		s.tourPanel(cx-195, bottom, 390, 58)
		back = s.button("tourBack", cx-185, bottom+9, 116, 40, tr.back, iPrev, enabled(light, t.step > showOpen)) || back
		forward = s.button("tourNext", cx-60, bottom+9, 128, 40, next, iNext, primary) || forward
		exit = s.button("tourExit", cx+77, bottom+9, 108, 40, tr.tourExit, iClose, ghost) || exit
	}

	switch {
	case exit:
		u.after = func() { u.tourAction(invitation) }
	case back && t.step > showOpen:
		u.after = func() { u.tourAction(t.step - 1) }
	case forward:
		u.after = func() { u.tourAction(t.step + 1) }
	}
}
