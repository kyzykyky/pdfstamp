package main

import (
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Feed events through Gio's router, including the same widget hit tests used by the OS.
func TestWorkspace(t *testing.T) {
	const width, height = 1240, 800
	lib, e := openLibrary(t.TempDir())
	check(t, e)
	defer lib.db.Close()
	u := &UI{theme: material.NewTheme(), lib: lib, buttons: map[string]*widget.Clickable{}}
	u.theme.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	u.theme.ContrastBg = blue
	u.theme.Fg = ink
	u.list.Axis = layout.Vertical
	check(t, u.reload())
	var router input.Router
	var ops op.Ops
	var win *headless.Window
	if os.Getenv("PDFSTAMP_SCREENSHOTS") == "1" {
		win, e = headless.NewWindow(width, height)
		check(t, e)
		defer win.Release()
		check(t, os.MkdirAll("tmp/ui", 0755))
	}
	frame := func(name string) {
		ops.Reset()
		g := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, height))}
		u.frame(surface{ctx: g, ui: u, dp: 1, w: width, h: height})
		router.Frame(&ops)
		if name != "" && win != nil {
			check(t, win.Frame(&ops))
			img := image.NewRGBA(image.Rect(0, 0, width, height))
			check(t, win.Screenshot(img))
			data, e := encodePNG(img)
			check(t, e)
			check(t, writeSafe("tmp/ui/"+name+".png", data))
		}
		if u.after != nil {
			cb := u.after
			u.after = nil
			cb()
		}
	}
	mouse := func(kind pointer.Kind, p point) {
		ev := pointer.Event{Source: pointer.Mouse, Kind: kind, Position: f32.Pt(float32(p.X), float32(p.Y))}
		if kind != pointer.Release {
			ev.Buttons = pointer.ButtonPrimary
		}
		router.Queue(ev)
		frame("")
	}
	click := func(p point) { mouse(pointer.Press, p); mouse(pointer.Release, p); frame("") }
	frame("start")
	click(point{835, 538})
	if u.doc == nil || len(u.doc.Items) != 2 {
		t.Fatal("demo button")
	}
	frame("demo")
	v := &u.view
	screen := func(p point) point { return point{258, 116}.add(v.origin).add(p.mul(v.scale)) }
	d := u.doc
	drag := func(a, b point) {
		mouse(pointer.Press, a)
		mouse(pointer.Move, b)
		mouse(pointer.Release, b)
		frame("")
	}
	orig := d.current().Pos
	drag(screen(orig), screen(orig.add(point{-38, 24})))
	if d.current() == nil || d.current().Pos.sub(orig.add(point{-38, 24})).len() > .1 {
		t.Fatal("move", d.current())
	}
	p := *d.current()
	pos := screen(p.Pos)
	m := point{0, -p.size().Y*v.scale/2 - 24}.rot(p.Angle)
	drag(pos.add(m), pos.add(m.rot(23)))
	if mathAbs(d.current().Angle-11) > .1 {
		t.Fatal("rotation", d.current().Angle)
	}
	p = *d.current()
	m = p.size().mul(v.scale / 2).rot(p.Angle)
	drag(pos.add(m), pos.add(m.mul(1.25)))
	if mathAbs(d.current().W/pt-50) > .1 {
		t.Fatal("resize", d.current().W/pt)
	}
	router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press})
	frame("")
	if mathAbs(d.current().W/pt-40) > .1 {
		t.Fatal("undo")
	}
	click(point{258 + 147, 90})
	if d.Page != 1 {
		t.Fatal("next page")
	}
	im, e := readImage("examples/stamp.jpg")
	check(t, e)
	u.edit = newPhoto(Asset{Name: "Печать для примера", Width: 40}, im)
	frame("processing")
	click(point{1128, 30})
	if len(u.assets) != 1 || d.current() == nil || d.current().Page != 1 {
		t.Fatal("insert")
	}
	frame("placed")
	drag(point{56, 337}, screen(point{375, 202}))
	if len(d.Items) != 4 || d.current().Pos.sub(point{375, 202}).len() > 1 {
		t.Fatal("drag from library", len(d.Items), d.current().Pos)
	}
	click(point{258 + 27, 90})
	click(screen(d.Items[1].Pos))
	if d.current() == nil {
		t.Fatal("select")
	}
	frame("workspace")
	click(point{1215, 163})
	if mathAbs(d.current().W/pt-41) > .05 {
		t.Fatal("width step")
	}
	click(point{1210, 390})
	if d.Page != 1 || d.current() == nil || d.current().Page != 1 {
		t.Fatal("move to page")
	}
	click(point{1100, 524})
	if len(d.Items) != 3 || len(u.assets) != 1 {
		t.Fatal("remove placement")
	}
	click(point{225, 341})
	if u.edit == nil || u.edit.meta.ID == "" {
		t.Fatal("edit asset")
	}
	u.edit.name.SetText("Другой образец")
	click(point{866, 32})
	if u.edit != nil || len(u.assets) != 1 || u.assets[0].Name != "Другой образец" {
		t.Fatal("rename asset")
	}
	u.edit = newPhoto(Asset{Name: "Проверка", Width: 35}, im)
	frame("")
	drag(point{130, 160}, point{785, 685})
	if u.edit.src.Rect.Dx() >= im.Rect.Dx() {
		t.Fatal("photo crop")
	}
	click(point{219, 97})
	if !u.edit.eraseMode {
		t.Fatal("eraser tool")
	}
	drag(point{425, 410}, point{500, 423})
	if u.edit.src.NRGBAAt(u.edit.src.Rect.Dx()/2, u.edit.src.Rect.Dy()/2).A != 0 {
		t.Fatal("eraser stroke")
	}
}
func mathAbs(n float64) float64 {
	if n < 0 {
		return -n
	}
	return n
}
