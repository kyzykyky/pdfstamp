package main

import (
	"gioui.org/io/key"
	"testing"
)

func TestCloseLayoutPopover(t *testing.T) {
	for _, scale := range []float64{1, 1.25} {
		b := newBench(t, scale)
		b.open("examples/invoice.pdf")
		d := b.doc
		b.frame()
		b.view.zoom = 1.5
		b.click(928, 90)
		if b.view.zoom != 1 || b.confirmCloseLayout {
			t.Fatal("fit")
		}
		open := func() {
			b.click(976, 90)
			if !b.confirmCloseLayout || b.doc != d {
				t.Fatal("open popover")
			}
		}
		open()
		if b.gpu != nil {
			b.capture("close-layout")
		}
		b.click(796, 200)
		if b.confirmCloseLayout || b.doc != d {
			t.Fatal("no")
		}
		open()
		b.pressKey(key.NameEscape, 0)
		if b.confirmCloseLayout || b.doc != d {
			t.Fatal("escape")
		}
		open()
		b.click(400, 300)
		if b.confirmCloseLayout || b.doc != d {
			t.Fatal("outside")
		}
		open()
		d.Page = 1
		d.dirt = map[int]int{1: 33}
		b.click(923, 200)
		if b.confirmCloseLayout || b.doc != nil || b.closing != closeIdle || b.view.paper.Size().X != 0 {
			t.Fatal("close")
		}
		b.openLayout(d.session.id)
		if b.doc == nil || b.doc.Page != 1 || b.doc.dirt[1] != 33 {
			t.Fatal("lost changes")
		}
		b.frame()
		openDoc := b.doc
		b.click(976, 90)
		b.pressKey(key.NameReturn, 0)
		if b.doc != nil || openDoc.pendingLayout() {
			t.Fatal("enter")
		}
	}
}
