package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestPagePanel(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	d := b.doc
	d.layer(false)
	d.Page = 2
	d.place(d.Items[0])
	d.Selected = -1
	d.Page = 0
	if a := d.objectOrder(); a[0] != 1 || a[1] != 0 || a[2] != 2 {
		t.Fatal(a)
	}
	b.frame()
	b.click(1090, 439)
	if d.Page != 2 || d.current() == nil || d.current().order != 3 {
		t.Fatal("select item on another page")
	}
	b.click(1176, 90)
	if d.current() != nil {
		t.Fatal("return to object list")
	}
	b.click(1204, 312)
	if len(d.Items) != 2 || d.Items[0].order != 2 || d.Items[1].order != 3 {
		t.Fatal("remove from another page", len(d.Items))
	}
	b.pressKey("Z", key.ModShortcut)
	if len(d.Items) != 3 {
		t.Fatal("undo removal")
	}
	b.goPage(0)
	b.frame()
	b.click(1126, 210)
	if b.gpu != nil {
		b.draw(b.windowFrame)
		b.capture("object-list")
	}
}

func TestPageGrain(t *testing.T) {
	b := newBench(t, 1)
	b.open("examples/invoice.pdf")
	d := b.doc
	d.Page = 1
	b.frame()
	b.queue(pointer.Press, point{1034, 210}, 1)
	b.frame()
	b.queue(pointer.Move, point{1140, 210}, 1)
	b.frame()
	b.queue(pointer.Release, point{1160, 210}, 1)
	b.frame()
	if len(d.past) != 1 || d.dirt[1] < 60 || !d.dirty() || !d.canExport() {
		t.Fatal("page slider", len(d.past), d.dirt)
	}
	b.pressKey("Z", key.ModShortcut)
	if d.dirty() || len(d.dirt) > 0 {
		t.Fatal("undo grain")
	}
	b.pressKey("Y", key.ModShortcut)
	b.goPage(0)
	b.frame()
	if b.pagePanel.slider.Value != 0 {
		t.Fatal("leaked grain")
	}
	b.goPage(1)
	b.frame()
	dir := t.TempDir()
	export := func(name string, current bool) *Document {
		path := filepath.Join(dir, name+".pdf")
		check(t, d.savePDF(path, current))
		doc, err := loadPDF(path)
		check(t, err)
		return doc
	}
	one := export("one", true)
	all := export("all", false)
	if d.dirty() {
		t.Fatal("dirty after save")
	}
	render := func(doc *Document, i int) []byte { im, err := doc.render(i, 1); check(t, err); return im.Pix }
	if !bytes.Equal(render(all, 0), render(d, 0)) {
		t.Fatal("changed clean page")
	}
	if bytes.Equal(render(all, 1), render(d, 1)) {
		t.Fatal("grain missing")
	}
	if !bytes.Equal(render(all, 1), render(one, 0)) {
		t.Fatal("single page export differs")
	}
	b.click(1029, 210)
	if !d.dirty() || len(d.dirt) != 0 {
		t.Fatal("reset grain")
	}
}

func TestInsertPopover(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	a, err := b.lib.save(Asset{Name: "Подпись", Width: 40}, fixture(t, "signature"))
	check(t, err)
	check(t, b.reload())
	b.frame()
	open := func() {
		b.click(54, 338)
		if b.insertion == nil || len(b.doc.Items) != 2 {
			t.Fatal("expected confirmation")
		}
	}
	open()
	if b.gpu != nil {
		b.capture("confirm-insert")
	}
	b.click(313, 369)
	if b.insertion != nil {
		t.Fatal("cancel")
	}
	open()
	b.pressKey(key.NameEscape, 0)
	open()
	b.click(700, 340)
	if b.insertion != nil || b.doc.current() == nil {
		t.Fatal("click outside")
	}
	open()
	b.click(462, 369)
	if b.insertion != nil || len(b.doc.Items) != 3 || b.doc.current().ID != a.ID {
		t.Fatal("insert once")
	}
}
