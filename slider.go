package main

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
)

type sliderState struct {
	Value    float32
	held     pointer.ID
	dragging bool
}

func (v *sliderState) Dragging() bool { return v.dragging }

func (s surface) slider(x, y, w float64, v *sliderState) {
	const radius = 7
	g, t := s.at(x, y, w, 26)
	defer t.Pop()
	width := w - 2*radius
	active := g.Enabled()
	if active {
		area := clip.Rect{Max: g.Constraints.Max}.Push(g.Ops)
		event.Op(g.Ops, v)
		pointer.CursorPointer.Add(g.Ops)
		area.Pop()
		for {
			raw, ok := g.Event(pointer.Filter{Target: v, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e := raw.(pointer.Event)
			switch e.Kind {
			case pointer.Cancel:
				v.dragging = false
				continue
			case pointer.Press:
				if v.dragging || (e.Source == pointer.Mouse && !e.Buttons.Contain(pointer.ButtonPrimary)) {
					continue
				}
				v.held, v.dragging = e.PointerID, true
				g.Execute(pointer.GrabCmd{Tag: v, ID: v.held})
				g.Execute(key.FocusCmd{})
			default:
				if !v.dragging || e.PointerID != v.held {
					continue
				}
			}
			// Use the same DPI-aware cursor as the canvas while captured, then
			// commit the release position even when the final drag was coalesced.
			v.Value = float32(clamp((g.pointerAt(e).X-radius)/width, 0, 1))
			if e.Kind == pointer.Release {
				v.dragging = false
			}
			s.ui.wake()
		}
	} else {
		v.dragging = false
	}
	fill, rail := blue, rgb(0xc4d2f1)
	if !active {
		fill, rail = rgb(0xa7b6c8), edge
	}
	pos := radius + float64(v.Value)*width
	g.box(radius, 12, width, 2, 1, rail)
	g.box(radius, 12, pos-radius, 2, 1, fill)
	if v.dragging {
		g.circle(pos, 13, 11, tint)
	}
	g.circle(pos, 13, radius, fill)
}
