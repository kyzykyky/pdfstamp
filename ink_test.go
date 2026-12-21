package main

import (
	"bytes"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"testing"
)

func TestInkEffects(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	b.frame()
	d := b.doc
	v := d.current()
	orig := *v
	pixels := bytes.Clone(v.Img.Pix)
	if v.inkKey().render() != v.Img {
		t.Fatal("zero effects should reuse original")
	}
	page := func(single bool) []byte {
		data, err := d.pdfBytes(single)
		check(t, err)
		doc, err := parsePDF("test.pdf", data)
		check(t, err)
		im, err := doc.render(0, 1.5)
		check(t, err)
		return im.Pix
	}
	plain := page(false)
	count := len(d.past)
	b.queue(pointer.Press, point{1050, 581}, 1)
	b.frame()
	for _, x := range []float64{1080, 1100, 1130, 1150} {
		b.queue(pointer.Move, point{x, 581}, 1)
		b.frame()
	}
	b.queue(pointer.Release, point{1150, 581}, 1)
	b.frame()
	if v.Dirt == 0 || v.Blur != 0 || len(d.past) != count+1 {
		t.Fatal("one slider gesture", v.Dirt, v.Blur, len(d.past)-count)
	}
	dirty := v.inkKey().render()
	if bytes.Equal(dirty.Pix, pixels) {
		t.Fatal("missing ink texture")
	}
	b.click(1085, 628)
	if v.Blur == 0 || len(d.past) != count+2 {
		t.Fatal("blur", v.Blur, len(d.past)-count)
	}
	both := v.inkKey().render()
	if bytes.Equal(both.Pix, dirty.Pix) || !bytes.Equal(both.Pix, v.inkKey().render().Pix) || !bytes.Equal(pixels, orig.Img.Pix) {
		t.Fatal("non-deterministic effect or source changed")
	}
	if b.gpu != nil {
		b.view.zoom = 1.65
		b.view.pan = point{0, -190}
		b.draw(b.windowFrame)
		b.draw(b.windowFrame)
		b.capture("ink")
	}
	if bytes.Equal(plain, page(false)) || !bytes.Equal(page(false), page(true)) {
		t.Fatal("export mismatch")
	}
	b.pressKey("Z", key.ModShortcut)
	if d.current().Blur != 0 || d.current().Dirt == 0 {
		t.Fatal("undo blur")
	}
	b.pressKey("Z", key.ModShortcut)
	if *d.current() != orig || d.dirty() {
		t.Fatal("restore original")
	}
	b.pressKey("Y", key.ModShortcut)
	if d.current().Dirt == 0 {
		t.Fatal("redo")
	}
}
