package main

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func (s surface) shade(tag any) clip.Stack {
	stack := clip.Rect{Max: s.Constraints.Max}.Push(s.Ops)
	event.Op(s.Ops, tag)
	pointer.CursorDefault.Add(s.Ops)
	s.box(0, 0, s.w, s.h, 0, col{R: 9, G: 23, B: 43, A: 170})
	return stack
}

type promptPanel struct {
	title, body, action string
	accept              func()
	destructive         bool
	scroll              widget.List
}

func (u *UI) message(title, body string) {
	u.prompt = &promptPanel{title: title, body: body, action: "OK"}
	u.wake()
}
func (u *UI) ask(body, action string, accept func()) {
	u.prompt = &promptPanel{title: tr.confirmTitle, body: body, action: action, accept: accept}
	u.wake()
}

func (p *promptPanel) layout(s surface) {
	u := s.ui
	defer s.shade(p).Pop()
	x, y := (s.w-540)/2, (s.h-236)/2
	s.tourPanel(x, y, 540, 236)
	s.label(x+26, y+16, 440, 40, 21, p.title, ink, true)
	p.scroll.Axis = layout.Vertical
	g, t := s.at(x+26, y+66, 488, 92)
	material.List(u.theme, &p.scroll).Layout(g.ctx, 1, func(gtx ctx, _ int) layout.Dimensions {
		l := material.Label(u.theme, 15, p.body)
		l.Color = muted
		return l.Layout(gtx)
	})
	t.Pop()
	cancel := s.button("promptX", x+488, y+16, 36, 36, "", iClose, light)
	if p.accept != nil && s.button("promptBack", x+188, y+174, 136, 38, tr.cancel, nil, light) {
		cancel = true
	}
	style := primary
	if p.destructive {
		style = alert
	}
	ok := s.button("promptOK", x+336, y+174, 178, 38, p.action, nil, style)
	if pressed(s, key.NameEscape, 0) || cancel {
		u.prompt = nil
		u.wake()
	} else if ok || (p.accept == nil && pressed(s, key.NameReturn, 0)) {
		u.prompt = nil
		u.after = p.accept
		u.wake()
	}
}

func (u *UI) startupPanel(s surface) {
	if u.prompt == nil {
		u.prompt = &promptPanel{title: "PDF Stamp", body: u.startupErr.Error(), action: tr.exitApp}
	}
	u.prompt.layout(s)
	if u.prompt == nil {
		u.after = func() { u.win.Perform(system.ActionClose) }
	}
}
