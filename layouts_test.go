package main

import (
	"bytes"
	"context"
	"gioui.org/io/key"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLayoutLibrary(t *testing.T) {
	b := newBench(t, 1)
	home := t.TempDir()
	path := filepath.Join(home, "Счёт на оплату № 34.pdf")
	pdf, err := os.ReadFile("examples/invoice.pdf")
	check(t, err)
	check(t, os.WriteFile(path, pdf, 0600))
	b.open(path)
	if b.prompt != nil || b.doc.session.id == "" {
		t.Fatal("open", b.prompt)
	}
	im, err := readImage("examples/stamp.jpg")
	check(t, err)
	p := newPhoto(Asset{Name: "Печать", Width: 38}, resize(im, 380))
	p.save(b.UI, true)
	d := b.doc
	v := d.current()
	v.Pos = point{450, 683}
	v.Angle = -11
	v.Dirt = 33
	v.filters.Clean = 36
	b.duplicate(*v)
	d.current().Pos = point{140, 668}
	d.current().Angle = 8
	d.layer(false)
	d.dirt = map[int]int{0: 36}
	d.session.due = time.Now().Add(-time.Second)
	b.frame()
	b.frame()
	if d.pendingLayout() {
		t.Fatal("autosave", b.prompt)
	}
	b.click(226, 89)
	if !b.libraryMenu {
		t.Fatal("menu")
	}
	if b.gpu != nil {
		b.capture("database-menu")
	}
	b.click(100, 173)
	if b.libraryMenu || b.picker == nil {
		t.Fatal("export")
	}
	b.waitDir()
	b.pressKey(key.NameEscape, 0)
	b.click(226, 89)
	b.click(100, 135)
	if b.libraryMenu || b.picker == nil {
		t.Fatal("import")
	}
	b.waitDir()
	b.pressKey(key.NameEscape, 0)
	b.click(188, 131)
	if !b.showLayouts || len(b.layouts) != 1 || b.layouts[0].Count != 2 {
		t.Fatal("tab", b.layouts, b.prompt)
	}
	if b.gpu != nil {
		b.draw(b.windowFrame)
		b.capture("layouts")
		b.frame()
	}
	check(t, b.lib.remove(b.assets[0].ID))
	check(t, os.Remove(path))
	b.doc = nil
	b.click(78, 328)
	if b.doc == nil || b.showLayouts || len(b.doc.Items) != 2 || b.doc.dirt[0] != 36 || b.doc.Items[0].order != d.Items[0].order {
		t.Fatal("reopen", b.prompt)
	}
	if !bytes.Equal(b.doc.Items[0].inkKey().render().Pix, d.Items[0].inkKey().render().Pix) {
		t.Fatal("render mismatch")
	}
	b.doc.Selected = 1
	b.doc.current().filters.Clean = 47
	b.doc.Page = 1
	if b.requestClose() {
		t.Fatal("close failed", b.prompt)
	}
	stored, err := b.lib.loadLayout(d.session.id)
	check(t, err)
	if stored.Page != 1 || stored.Items[1].filters.Clean != 47 {
		t.Fatal("save on exit")
	}
	_, err = stored.pdfBytes(false)
	check(t, err)
	out := filepath.Join(home, "copy.pdf")
	check(t, b.lib.original(d.session.id, out))
	got, err := os.ReadFile(out)
	check(t, err)
	if !bytes.Equal(got, pdf) {
		t.Fatal("original")
	}
	b.click(188, 131)
	b.click(220, 394)
	if b.prompt == nil {
		t.Fatal("confirm delete")
	}
	b.click(740, 475)
	if b.doc != nil || len(b.layouts) != 0 {
		t.Fatal("delete")
	}
}
func TestWorkbookLayout(t *testing.T) {
	b := newBench(t, 1)
	dir := t.TempDir()
	path := filepath.Join(dir, "Invoice.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	check(t, book.SetCellValue("Sheet1", "A1", "Invoice"))
	check(t, book.SaveAs(path))
	data, err := os.ReadFile(path)
	check(t, err)
	d, err := (officeChoice{engine: builtIn}).convert(context.Background(), path, fitWidth)
	check(t, err)
	b.trackLayout(d)
	check(t, os.Remove(path))
	copy, err := b.lib.loadLayout(d.session.id)
	check(t, err)
	if !bytes.Equal(copy.pdfData, d.pdfData) {
		t.Fatal("lost PDF")
	}
	out := filepath.Join(dir, "copy.xlsx")
	check(t, b.lib.original(d.session.id, out))
	got, err := os.ReadFile(out)
	check(t, err)
	if !bytes.Equal(data, got) {
		t.Fatal("lost workbook")
	}
}
