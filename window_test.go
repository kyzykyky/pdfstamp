package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"github.com/xuri/excelize/v2"
)

func TestExternalFiles(t *testing.T) {
	t.Setenv("PDFSTAMP_SOFFICE", "")
	b := newBench(t, 1)
	b.drops = make(chan string, 1)
	drop := func(path string) { b.queueDrop(path); b.draw(b.windowFrame) }
	drop("examples/invoice.pdf")
	doc := b.doc
	if doc == nil || b.importing != nil {
		t.Fatal("PDF drop")
	}
	drop("examples/signature.jpg")
	if b.edit == nil || b.doc != doc || len(b.assets) != 0 {
		t.Fatal("image drop")
	}
	photo := b.edit
	drop("examples/stamp.jpg")
	if b.edit != photo || b.prompt == nil {
		t.Fatal("replaced unsaved edit")
	}
	b.pressKey(key.NameEscape, 0)
	b.edit = nil
	b.demo()
	b.doc.current().W += 1
	dirty := b.doc
	drop("examples/invoice.pdf")
	if b.prompt == nil || b.doc != dirty {
		t.Fatal("discarded work")
	}
	b.pressKey(key.NameEscape, 0)
	b.doc = doc
	for _, bad := range []string{"", "unsupported.docx", "missing.xls"} {
		drop(bad)
		if b.prompt == nil || b.doc != doc {
			t.Fatal("invalid drop", bad)
		}
		b.pressKey(key.NameEscape, 0)
	}
	dir := t.TempDir()
	book := excelize.NewFile()
	defer book.Close()
	check(t, book.SetCellValue("Sheet1", "A1", "Счёт 42"))
	path := filepath.Join(dir, "Счёт.XLSX")
	data, err := book.WriteToBuffer()
	check(t, err)
	check(t, os.WriteFile(path, data.Bytes(), 0600))
	drop(path)
	if b.importing == nil || b.importing.path != path || b.importing.done != nil || b.doc != doc {
		t.Fatal("expected Excel print options")
	}
	b.pressKey(key.NameEscape, 0)
	if b.importing != nil || b.doc != doc {
		t.Fatal("cancel dropped workbook")
	}
	drop(path)
	b.importing.office.engine = builtIn
	b.pressKey(key.NameReturn, 0)
	deadline := time.Now().Add(15 * time.Second)
	for b.importing != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		b.draw(b.windowFrame)
	}
	if b.importing != nil || b.prompt != nil || b.doc == doc || b.doc.PDF.NumPages() != 1 {
		t.Fatal("convert dropped workbook")
	}
}

func TestWindowCaption(t *testing.T) {
	b := newBench(t, 1.25)
	b.demo()
	b.config.Mode = app.Maximized
	b.draw(b.windowFrame)
	if b.gpu != nil {
		b.capture("desktop")
	}
	for _, a := range []system.Action{system.ActionMinimize, system.ActionUnmaximize, system.ActionClose} {
		if b.buttons["caption"+a.String()] == nil {
			t.Fatal(a)
		}
	}
	from := b.screen(b.doc.current().Pos).add(point{0, captionHeight})
	to := from.add(point{-42, -45})
	before := b.doc.current().Pos
	b.queue(pointer.Press, from, 1)
	b.draw(b.windowFrame)
	b.queue(pointer.Move, to, 1)
	b.draw(b.windowFrame)
	b.queue(pointer.Release, to, 1)
	b.draw(b.windowFrame)
	if b.doc.current() == nil || b.doc.current().Pos.sub(before).mul(b.view.scale).sub(to.sub(from)).len() > 1 {
		t.Fatal("title bar shifted canvas coordinates")
	}
}
