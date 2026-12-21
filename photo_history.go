package main

import (
	"image"

	"gioui.org/op/paint"
)

// Pixels are shared across filter changes. An eraser stroke takes a private
// copy before touching any pixels. A crop already produces a new buffer.
type photoState struct {
	src                    *image.NRGBA
	clean, noise, strength float32
	tone                   int
	dirt, blur             float32
}

type photoHistory struct {
	past, future []photoState
	pending      *photoState
}

func (p *photoEditor) state() photoState {
	return photoState{p.src, p.clean.Value, p.noise.Value, p.strength.Value, p.tone, p.dirt.Value, p.blur.Value}
}

func (p *photoEditor) restore(st photoState) {
	p.src, p.tone = st.src, st.tone
	p.dirt.Value, p.blur.Value = st.dirt, st.blur
	p.clean.Value, p.noise.Value, p.strength.Value = st.clean, st.noise, st.strength
	p.drag, p.showOrig, p.msg = false, false, ""
	p.original = paint.NewImageOp(p.src)
	p.preview = nil
	p.update()
}

func pushPhoto(stack []photoState, state photoState) []photoState {
	stack = append(stack, state)
	// Limit both the number of edits and the memory retained by large scans.
	const budget = 96 << 20
	seen := map[*image.NRGBA]bool{}
	size := 0
	for i := len(stack) - 1; i >= 0; i-- {
		im := stack[i].src
		if !seen[im] {
			size += len(im.Pix)
			seen[im] = true
		}
		if size > budget || len(stack)-i > 64 {
			clear(stack[:i+1])
			return stack[i+1:]
		}
	}
	return stack
}

func (p *photoEditor) recordEdit(before photoState) {
	h := &p.history
	if p.drag || p.panel().dragging() {
		if h.pending == nil {
			h.pending = &before
		}
		return
	}
	if h.pending != nil {
		before = *h.pending
		h.pending = nil
	}
	if before != p.state() {
		h.past = pushPhoto(h.past, before)
		h.future = nil
	}
}

func (p *photoEditor) cancelDrag() {
	if p.history.pending != nil {
		p.restore(*p.history.pending)
	}
	p.drag = false
}

func (p *photoEditor) undo(redo bool) {
	h := &p.history
	if h.pending != nil {
		return
	}
	from, to := &h.past, &h.future
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	last := len(*from) - 1
	*to = pushPhoto(*to, p.state())
	p.restore((*from)[last])
	(*from)[last] = photoState{}
	*from = (*from)[:last]
}
