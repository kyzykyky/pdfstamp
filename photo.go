package main

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"image"
	"math"
	"strings"
)

type photoEditor struct {
	meta                           Asset
	orig, src, preview             *image.NRGBA
	pic, original                  paint.ImageOp
	name, width                    widget.Editor
	clean, noise, strength         widget.Float
	opts                           settings
	tone                           int
	raw, showOrig, eraseMode, drag bool
	start, last                    point
	msg                            string
	history                        photoHistory
	held                           pointer.ID
}

func newPhoto(a Asset, im *image.NRGBA) *photoEditor {
	p := &photoEditor{meta: a, orig: im}
	p.name.MaxLen = 100
	p.name.SetText(a.Name)
	p.width.Filter = "0123456789.,"
	p.width.MaxLen = 6
	p.width.SetText(fmt.Sprintf("%.1f", a.Width))
	p.reset()
	return p
}
func (p *photoEditor) reset() {
	p.clean.Value = float32(normal.Clean) / 80
	p.noise.Value = float32(normal.Noise) / 16
	p.strength.Value = float32(normal.Strength-50) / 150
	p.raw = !p.orig.Opaque() || p.meta.ID != ""
	p.src = resize(p.orig, 2400)
	p.preview = nil
	p.original = paint.NewImageOp(p.src)
	p.msg = ""
	p.eraseMode = false
	p.showOrig = false
	p.drag = false
	p.tone = 0
}
func (p *photoEditor) update() {
	cur := settings{int(math.Round(float64(p.clean.Value) * 80)), int(math.Round(float64(p.noise.Value) * 16)), 50 + int(math.Round(float64(p.strength.Value)*150)), p.raw, p.tone}
	if p.preview == nil || cur != p.opts {
		p.preview = process(p.src, cur)
		p.pic = paint.NewImageOp(p.preview)
		p.opts = cur
	}
}
func (p *photoEditor) save(u *UI, insert bool) {
	width, e := number(p.width.Text())
	if e != nil || width < 1 || width > 500 {
		p.msg = tr.enterWidth
		return
	}
	img, e := trim(p.preview)
	if e != nil {
		p.msg = e.Error()
		return
	}
	a := p.meta
	a.Width = width
	a.Name = strings.TrimSpace(p.name.Text())
	a, e = u.lib.save(a, img)
	if e != nil {
		p.msg = e.Error()
		return
	}
	if u.fail(u.reload()) {
		return
	}
	u.search.SetText("")
	u.edit = nil
	u.notice(fmt.Sprintf(tr.savedToLibrary, a.Name))
	if insert && u.doc != nil {
		u.insert(a, nil)
	}
}
func (p *photoEditor) layout(s surface) {
	u := s.ui
	if p.keys(s) {
		return
	}
	s.box(0, 0, s.w, 64, 0, dark)
	if s.button("cancel", 16, 13, 113, 38, tr.back, iPrev, inverse) {
		u.edit = nil
		return
	}
	title := tr.newImage
	if p.meta.ID != "" {
		title = tr.editImage
	}
	s.label(151, 0, s.w-750, 64, 17, title, white, true)
	u.shortcutButton(s, s.w-592)
	h := &p.history
	s.historyButtons("image", s.w-547, len(h.past) > 0, len(h.future) > 0, p.undo)
	if u.spot == nil {
		before := p.state()
		defer func() { p.recordEdit(before) }()
	}
	if s.button("keep", s.w-453, 13, 208, 38, tr.saveToLibrary, iCheck, inverse) {
		u.after = func() { p.save(u, false) }
	}
	ready := accent
	if u.doc == nil {
		ready = darkOff
	}
	if s.button("paste", s.w-231, 13, 215, 38, tr.saveAndInsert, iAdd, ready) {
		u.after = func() { p.save(u, true) }
	}
	x, w := s.w-314, 274.0
	s.box(x-20, 64, 334, s.h-64, 0, white)
	s.label(x, 78, w, 23, 13, tr.name, muted, true)
	s.tourTarget("imageName", x, 104, w, 41)
	s.input(x, 106, w, 37, &p.name, tr.nameHint, false)
	s.label(x, 157, 175, 35, 13, tr.pageWidth, ink, false)
	s.input(x+179, 157, w-179, 35, &p.width, "40", false)
	s.box(x, 211, w, 1, 0, edge)
	s.label(x, 222, w, 30, 17, tr.processing, ink, true)
	if s.button("clean", x, 262, 158, 34, tr.removeBackground, nil, sel(!p.raw)) {
		p.raw = false
	}
	if s.button("raw", x+164, 262, 110, 34, tr.asIs, nil, sel(p.raw)) {
		p.raw = true
	}
	for i, item := range []struct {
		name    string
		v       *widget.Float
		display int
	}{
		{tr.backgroundRemoval, &p.clean, int(p.clean.Value*80 + .5)}, {tr.removeSpecks, &p.noise, int(p.noise.Value*16 + .5)}, {tr.saturation, &p.strength, 50 + int(p.strength.Value*150+.5)},
	} {
		y := 312 + float64(i)*63
		if item.v == &p.strength {
			s.tourTarget("contrast", x, y, w, 50)
		}
		s.label(x, y, 193, 23, 13, item.name, ink, false)
		s.mid(x+202, y, 72, 23, 13, fmt.Sprint(item.display), blue, true)
		g := s
		if p.raw {
			g.ctx = s.Disabled()
		}
		g.slider(x, y+24, w, item.v)
	}
	if s.button("ink", x, 499, w, 33, []string{tr.allInk, tr.blueInk, tr.blackInk}[p.tone], nil, chosen) {
		p.tone = (p.tone + 1) % 3
		p.raw = false
	}
	p.update()
	if s.button("reset", x, 539, w, 32, tr.reset, iReset, light) {
		p.reset()
		p.update()
	}
	if p.meta.ID != "" {
		if s.button("png", x, 578, 128, 32, tr.exportPNG, iSave, light) {
			u.after = func() {
				clean, e := trim(p.preview)
				if u.fail(e) {
					return
				}
				data, e := encodePNG(clean)
				if u.fail(e) {
					return
				}
				u.chooseSave("image.png", "png", func(out string) {
					if !u.fail(writeSafe(out, data)) {
						p.msg = tr.pngSaved
					}
				})
			}
		}
		if s.button("drop", x+137, 578, 137, 32, tr.deleteImage, iDelete, alert) {
			u.after = func() {
				u.ask(fmt.Sprintf(tr.confirmDelete, p.meta.Name), tr.deleteImage, func() {
					if !u.fail(u.lib.remove(p.meta.ID)) {
						u.edit = nil
						u.fail(u.reload())
						u.notice(tr.imageDeleted)
					}
				})
			}
		}
	}
	s.box(0, 64, x-20, s.h-64, 0, desk)
	if s.button("crop", 18, 80, 130, 34, tr.crop, iCrop, sel(!p.eraseMode)) {
		p.eraseMode = false
	}
	if s.button("eraser", 156, 80, 114, 34, tr.eraser, iPen, sel(p.eraseMode)) {
		p.eraseMode = true
		p.showOrig = false
	}
	if s.button("compare", x-200, 80, 160, 34, map[bool]string{true: tr.result, false: tr.original}[p.showOrig], iPic, light) {
		p.showOrig = !p.showOrig
	}
	previewWidth := x - 60
	if s.ui.spot != nil {
		// Leave room for the tutorial card without covering the preview.
		previewWidth -= tourCardWidth + 12
	}
	g, t := s.at(20, 132, previewWidth, s.h-224)
	p.workarea(g)
	t.Pop()
	if s.ui.spot != nil {
		return
	}
	tip := tr.cropHint
	if p.eraseMode {
		tip = tr.eraseHint
	}
	s.mid(16, s.h-78, x-52, 27, 13, tip, ink, false)
	if p.msg != "" {
		s.mid(12, s.h-48, x-44, 34, 14, p.msg, danger, true)
	} else {
		s.mid(16, s.h-48, x-52, 26, 12, tr.transparencyHint, muted, false)
	}
}
func sel(on bool) int {
	if on {
		return chosen
	}
	return light
}
func (p *photoEditor) workarea(s surface) {
	defer clip.Rect{Max: s.Constraints.Max}.Push(s.Ops).Pop()
	size := point{float64(p.src.Rect.Dx()), float64(p.src.Rect.Dy())}
	k := min(s.w/size.X, s.h/size.Y)
	area := size.mul(k)
	base := (point{s.w, s.h}).sub(area).mul(.5)
	r := clip.Rect(s.rect(base.X, base.Y, area.X, area.Y)).Push(s.Ops)
	s.box(base.X, base.Y, area.X, area.Y, 0, white)
	for j := 0; float64(j)*14 < area.Y; j++ {
		for i := j % 2; float64(i)*14 < area.X; i += 2 {
			s.box(base.X+float64(i)*14, base.Y+float64(j)*14, 14, 14, 0, rgb(0xe6e9ec))
		}
	}
	pic := p.pic
	if p.showOrig {
		pic = p.original
	}
	s.image(pic, base.X, base.Y, area.X, area.Y)
	event.Op(s.Ops, p)
	pointer.CursorCrosshair.Add(s.Ops)
	r.Pop()
	for {
		ev, ok := s.Event(pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		if p.drag && e.Kind != pointer.Cancel && (p.held != e.PointerID || e.Kind == pointer.Press) {
			continue
		}
		pt := s.pointerAt(e).sub(base).mul(1 / k)
		pt.X = clamp(pt.X, 0, size.X)
		pt.Y = clamp(pt.Y, 0, size.Y)
		if e.Kind == pointer.Cancel {
			if p.drag {
				p.cancelDrag()
			}
			continue
		}
		if e.Kind == pointer.Press {
			before := p.state()
			p.history.pending = &before
			p.held = e.PointerID
			if p.eraseMode {
				p.src = resize(p.src, 2400)
			}
			p.start = pt
			p.last = pt
			p.drag = true
			s.Execute(pointer.GrabCmd{Tag: p, ID: e.PointerID})
			s.Execute(key.FocusCmd{})
		}
		if !p.drag {
			continue
		}
		if p.eraseMode {
			radius := max(1, int(10/k))
			diff := pt.sub(p.last)
			n := max(1, int(diff.len()*2/float64(radius)))
			for i := 0; i <= n; i++ {
				a := p.last.add(diff.mul(float64(i) / float64(n)))
				center := image.Pt(int(a.X), int(a.Y))
				erase(p.src, center, radius)
				erase(p.preview, center, radius)
			}
			p.original = paint.NewImageOp(p.src)
			p.pic = paint.NewImageOp(p.preview)
		}
		p.last = pt
		if e.Kind == pointer.Release {
			p.drag = false
			if p.eraseMode {
				p.preview = nil
				p.update()
			} else {
				crop := image.Rect(int(p.start.X), int(p.start.Y), int(pt.X), int(pt.Y)).Intersect(p.src.Rect)
				if crop.Dx() >= 8 && crop.Dy() >= 8 {
					p.src = resize(p.src.SubImage(crop), 2400)
					p.original = paint.NewImageOp(p.src)
					p.preview = nil
					p.update()
				}
			}
		}
		s.ui.wake()
	}
	if p.drag && !p.eraseMode {
		a, b := p.start.mul(k).add(base), p.last.mul(k).add(base)
		x, y := min(a.X, b.X), min(a.Y, b.Y)
		w, h := math.Abs(a.X-b.X), math.Abs(a.Y-b.Y)
		s.box(x, y, w, h, 0, col{R: 55, G: 95, B: 243, A: 36})
		s.border(x, y, w, h, 0, blue)
	}
}
