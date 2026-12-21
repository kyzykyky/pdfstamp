package main

import (
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"image"
	"image/color"
	"math"
)

type col = color.NRGBA
type ctx = layout.Context

func rgb(v uint32) col { return col{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255} }

var (
	white  = rgb(0xffffff)
	ink    = rgb(0x182c43)
	muted  = rgb(0x617489)
	edge   = rgb(0xdbe3ec)
	dark   = rgb(0x132940)
	mild   = rgb(0xf3f6fa)
	desk   = rgb(0xe6ecf3)
	blue   = rgb(0x265ed7)
	tint   = rgb(0xe9f0ff)
	mint   = rgb(0x70e4c8)
	green  = rgb(0x0c7768)
	danger = rgb(0xba3c47)
)

func icon(b []byte) *widget.Icon {
	v, e := widget.NewIcon(b)
	if e != nil {
		panic(e)
	}
	return v
}

var (
	iMore        = icon(icons.NavigationMoreHoriz)
	iAdd         = icon(icons.ContentAdd)
	iMinus       = icon(icons.ContentRemove)
	iSearch      = icon(icons.ActionSearch)
	iOpen        = icon(icons.FileFolderOpen)
	iNewFolder   = icon(icons.FileCreateNewFolder)
	iSave        = icon(icons.FileFileDownload)
	iEdit        = icon(icons.ImageTune)
	iDelete      = icon(icons.ActionDelete)
	iCopy        = icon(icons.ContentContentCopy)
	iCheck       = icon(icons.ActionDone)
	iPrev        = icon(icons.NavigationChevronLeft)
	iNext        = icon(icons.NavigationChevronRight)
	iClose       = icon(icons.NavigationClose)
	iUndo        = icon(icons.ContentUndo)
	iRedo        = icon(icons.ContentRedo)
	iFilter      = icon(icons.ContentFilterList)
	iSort        = icon(icons.ContentSort)
	iFit         = icon(icons.ActionAspectRatio)
	iPic         = icon(icons.EditorInsertPhoto)
	iPDF         = icon(icons.EditorInsertDriveFile)
	iFront       = icon(icons.ActionFlipToFront)
	iBack        = icon(icons.ActionFlipToBack)
	iReset       = icon(icons.ActionRestore)
	iImport      = icon(icons.FileFileUpload)
	iRotateLeft  = icon(icons.ImageRotateLeft)
	iRotateRight = icon(icons.ImageRotateRight)
	iCrop        = icon(icons.ImageCrop)
	iPen         = icon(icons.EditorModeEdit)
	iSchool      = icon(icons.SocialSchool)
	iKeyboard    = icon(icons.HardwareKeyboard)
	iTouch       = icon(icons.ActionTouchApp)
)

type surface struct {
	ctx
	ui     *UI
	dp     float64
	w, h   float64
	offset image.Point // actual window position in device pixels, including rounding
}

func (s surface) px(x float64) int            { return int(math.Round(x * s.dp)) }
func (s surface) pt(x, y float64) image.Point { return image.Pt(s.px(x), s.px(y)) }
func (s surface) rect(x, y, w, h float64) image.Rectangle {
	return image.Rectangle{Min: s.pt(x, y), Max: s.pt(x+w, y+h)}
}
func (s surface) at(x, y, w, h float64) (surface, op.TransformStack) {
	delta := s.pt(x, y)
	s.offset = s.offset.Add(delta)
	t := op.Offset(delta).Push(s.Ops)
	s.Constraints = layout.Exact(s.pt(w, h))
	s.w = w
	s.h = h
	return s, t
}
func (s surface) box(x, y, w, h, r float64, c col) {
	if w <= 0 || h <= 0 {
		return
	}
	rect := s.rect(x, y, w, h)
	if r == 0 {
		paint.FillShape(s.Ops, c, clip.Rect(rect).Op())
	} else {
		paint.FillShape(s.Ops, c, clip.UniformRRect(rect, s.px(r)).Op(s.Ops))
	}
}
func (s surface) circle(x, y, r float64, c col) {
	paint.FillShape(s.Ops, c, clip.Ellipse(s.rect(x-r, y-r, r*2, r*2)).Op(s.Ops))
}
func (s surface) border(x, y, w, h, r float64, c col) {
	p := clip.UniformRRect(s.rect(x, y, w, h), s.px(r)).Path(s.Ops)
	paint.FillShape(s.Ops, c, clip.Stroke{Path: p, Width: float32(s.dp)}.Op())
}
func (s surface) txt(x, y, w, h, sz float64, str string, c col, bold bool, align text.Alignment) {
	if w <= 0 {
		return
	}
	g, o := s.at(x, y, w, h)
	defer o.Pop()
	defer clip.Rect{Max: g.Constraints.Max}.Push(s.Ops).Pop()
	label := material.Label(s.ui.theme, unit.Sp(sz), str)
	label.MaxLines = 1
	label.Color = c
	label.Alignment = align
	if bold {
		label.Font.Weight = font.Bold
	}
	g.Constraints.Min.Y = 0
	m := op.Record(s.Ops)
	d := label.Layout(g.ctx)
	call := m.Stop()
	defer op.Offset(image.Pt(0, (s.px(h)-d.Size.Y)/2)).Push(s.Ops).Pop()
	call.Add(s.Ops)
}
func (s surface) label(x, y, w, h, sz float64, str string, c col, bold bool) {
	s.txt(x, y, w, h, sz, str, c, bold, text.Start)
}
func (s surface) mid(x, y, w, h, sz float64, str string, c col, bold bool) {
	s.txt(x, y, w, h, sz, str, c, bold, text.Middle)
}
func (s surface) ico(x, y, size float64, i *widget.Icon, c col) {
	if i == nil {
		return
	}
	g, t := s.at(x, y, size, size)
	defer t.Pop()
	i.Layout(g.ctx, c)
}
func (s surface) image(img paint.ImageOp, x, y, w, h float64) {
	sz := img.Size()
	if sz.X == 0 || sz.Y == 0 || w <= 0 || h <= 0 {
		return
	}
	tm := f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(w*s.dp/float64(sz.X)), float32(h*s.dp/float64(sz.Y)))).Offset(f32.Pt(float32(x*s.dp), float32(y*s.dp)))
	defer op.Affine(tm).Push(s.Ops).Pop()
	img.Add(s.Ops)
	paint.PaintOp{}.Add(s.Ops)
}
func (s surface) contain(pic paint.ImageOp, x, y, w, h float64) {
	v := pic.Size()
	if v.X == 0 || v.Y == 0 {
		return
	}
	k := min(w/float64(v.X), h/float64(v.Y))
	a, b := k*float64(v.X), k*float64(v.Y)
	s.image(pic, x+(w-a)*.5, y+(h-b)*.5, a, b)
}

const (
	ghost = iota
	primary
	light
	inverse
	accent
	alert
	disabled
	chosen
	darkOff
)

func (s surface) button(id string, x, y, w, h float64, str string, ic *widget.Icon, style int) bool {
	s.tourTarget(id, x, y, w, h)
	g, t := s.at(x, y, w, h)
	defer t.Pop()
	b := s.ui.buttons[id]
	if b == nil {
		b = &widget.Clickable{}
		s.ui.buttons[id] = b
	}
	enabled := style != disabled && style != darkOff
	if !enabled {
		g.ctx = g.Disabled()
	}
	hit := b.Clicked(g.ctx) && enabled
	if hit {
		s.ui.wake()
	}
	b.Layout(g.ctx, func(gtx ctx) layout.Dimensions {
		bg, fg, hover := col{}, ink, desk
		switch style {
		case primary:
			bg, fg, hover = blue, white, rgb(0x174dbc)
		case light:
			bg, fg, hover = mild, ink, desk
		case inverse:
			bg, fg, hover = rgb(0x284159), white, rgb(0x385673)
		case accent:
			bg, fg, hover = mint, dark, rgb(0x55cdb1)
		case chosen:
			bg, fg, hover = tint, blue, rgb(0xdbebff)
		case alert:
			bg, fg, hover = rgb(0xfff1f2), danger, rgb(0xffe1e3)
		case disabled:
			bg, fg = mild, rgb(0x99aabd)
		case darkOff:
			bg, fg = rgb(0x233a50), rgb(0x8295a8)
		}
		if enabled {
			pointer.CursorPointer.Add(s.Ops)
			if b.Hovered() || b.Pressed() {
				bg = hover
			}
		}
		if bg.A != 0 {
			g.box(0, 0, w, h, 8, bg)
		}
		if str == "" {
			g.ico((w-18)/2, (h-18)/2, 18, ic, fg)
		} else if ic == nil {
			g.mid(4, 0, w-8, h, 13, str, fg, true)
		} else {
			g.ico(11, (h-18)/2, 18, ic, fg)
			g.mid(29, 0, w-36, h, 13, str, fg, true)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	return hit
}
func enabled(style int, on bool) int {
	if !on {
		return disabled
	}
	return style
}
func (s surface) input(x, y, w, h float64, ed *widget.Editor, hint string, search bool) {
	ed.SingleLine = true
	line := edge
	if s.Focused(ed) {
		line = blue
	}
	s.box(x, y, w, h, 8, white)
	s.border(x, y, w, h, 8, line)
	off := 10.0
	if search {
		s.ico(x+10, y+(h-18)/2, 18, iSearch, muted)
		off = 36
	}
	g, t := s.at(x+off, y+1, w-off-9, h-2)
	defer t.Pop()
	a := material.Editor(s.ui.theme, ed, hint)
	a.TextSize = 14
	a.HintColor = muted
	// Let Gio measure the line at its natural height. W preserves Min.Y,
	// making both the placeholder and the editable line stick to the top.
	layout.Center.Layout(g.ctx, func(gtx ctx) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return a.Layout(gtx)
	})
}
