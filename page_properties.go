package main

import (
	"fmt"
	"sort"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type pageProperties struct {
	slider    sliderState
	adjusting bool
	page      int
	noise     paint.ImageOp
	list      widget.List
	thumbs    map[int]paint.ImageOp
}

func (d *Document) objectOrder() []int {
	indices := make([]int, len(d.Items))
	for i := range indices {
		indices[i] = i
	}
	// A change in stacking order must not change the order of this list.
	sort.SliceStable(indices, func(i, j int) bool { return d.Items[indices[i]].order < d.Items[indices[j]].order })
	return indices
}

func (p *pageProperties) layout(s surface) {
	u := s.ui
	d := u.doc
	sz, _ := d.size(d.Page)
	s.label(16, 49, 202, 23, 13, tr.pageSize, muted, false)
	s.label(16, 71, 202, 26, 15, fmt.Sprintf(tr.pageDimensions, sz.X/pt, sz.Y/pt), ink, true)
	if !d.signed {
		if p.page != d.Page {
			p.slider = sliderState{}
		}
		if !p.slider.Dragging() {
			p.slider.Value = float32(d.dirt[d.Page]) / 100
			p.adjusting = false
			p.page = d.Page
		}
		s.label(16, 108, 158, 23, 13, tr.sheetGrain, ink, true)
		s.slider(16, 134, 198, &p.slider)
		value := int(p.slider.Value*100 + .5)
		s.mid(169, 108, 49, 23, 13, fmt.Sprintf("%d%%", value), blue, true)
		if value != d.dirt[d.Page] {
			var before snapshot
			if !p.adjusting {
				before = d.copyState()
			}
			if value == 0 {
				delete(d.dirt, d.Page)
			} else {
				if d.dirt == nil {
					d.dirt = make(map[int]int)
				}
				d.dirt[d.Page] = value
			}
			if !p.adjusting {
				d.record(before)
			}
			p.adjusting = true
			u.wake()
		}
	}
	s.box(16, 173, 198, 1, 0, edge)
	s.label(16, 182, 202, 30, 15, fmt.Sprintf(tr.objectCount, len(d.Items)), ink, true)
	if len(d.Items) == 0 {
		lines := []string{tr.selectHint, tr.orAddHint, tr.fromLibraryHint, "", tr.resizeHint, tr.rotateHint, "", tr.preciseHint, tr.shiftHint}
		for i, l := range lines {
			s.label(16, 228+float64(i)*22, 202, 21, 13, l, muted, false)
		}
		return
	}
	order := d.objectOrder()
	if p.thumbs == nil {
		p.thumbs = make(map[int]paint.ImageOp)
	}
	p.list.Axis = layout.Vertical
	g, t := s.at(8, 220, s.w-10, s.h-228)
	defer t.Pop()
	material.List(u.theme, &p.list).Layout(g.ctx, len(order), func(gtx ctx, i int) layout.Dimensions {
		z := g
		z.ctx = gtx
		w := float64(gtx.Constraints.Max.X)/s.dp - 4
		idx := order[i]
		item := d.Items[idx]
		id := strconv.Itoa(item.order)
		style := light
		if item.Page == d.Page {
			style = chosen
		}
		z.box(2, 1, w-3, 56, 9, mild)
		if z.button("object"+id, 2, 1, w-40, 56, "", nil, style) {
			s.Execute(key.FocusCmd{})
			u.goPage(item.Page)
			u.view.zoom = 1
			u.view.pan = point{}
			d.Selected = idx
			u.wake()
		}
		thumb, ok := p.thumbs[item.order]
		if !ok {
			thumb = paint.NewImageOp(resize(item.Img, 96))
			p.thumbs[item.order] = thumb
		}
		z.box(8, 9, 40, 40, 6, white)
		z.contain(thumb, 10, 11, 36, 36)
		z.label(55, 6, w-98, 23, 13, item.Name, ink, true)
		z.label(55, 28, w-98, 22, 12, fmt.Sprintf(tr.objectPage, item.Page+1), muted, false)
		if z.button("removeObject"+id, w-36, 12, 32, 34, "", iDelete, ghost) {
			u.after = func() { d.removeAt(idx) }
		}
		return layout.Dimensions{Size: z.pt(w, 63)}
	})
}
