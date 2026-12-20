package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/pointer"
)

func (b *benchUI) click(x, y float64) {
	p := point{x, y}
	b.queue(pointer.Move, p, 1)
	b.queue(pointer.Press, p, 1)
	b.frame()
	b.queue(pointer.Release, p, 1)
	b.frame()
	b.frame()
}
func TestImportPanel(t *testing.T) {
	b := newBench(t, 1)
	b.importing = &workbookImport{path: "Счёт за декабрь.xlsx"}
	b.frame()
	if b.gpu != nil {
		b.capture("excel")
	}
	b.click(382, 418)
	if b.importing == nil || b.importing.mode != fitPage {
		t.Fatal("second print mode")
	}
	b.click(382, 480)
	if b.importing == nil || b.importing.mode != fromWorkbook {
		t.Fatal("original print mode")
	}
	b.click(677, 574)
	if b.importing != nil {
		t.Fatal("cancel dialog")
	}
}

func TestCurrentPage(t *testing.T) {
	d, err := loadPDF("examples/invoice.pdf")
	check(t, err)
	stamp := fixture(t, "stamp")
	for _, page := range []int{0, 2} {
		d.Page = page
		d.place(Placement{Img: stamp, Pos: point{200, 275}, W: 110, Angle: -9, Opacity: .83})
	}
	dir := t.TempDir()
	one, all := filepath.Join(dir, "one.pdf"), filepath.Join(dir, "all.pdf")
	check(t, d.savePDF(one, true))
	if !d.dirty() {
		t.Fatal("saved only one page")
	}
	check(t, d.export(all))
	a, err := loadPDF(one)
	check(t, err)
	b, err := loadPDF(all)
	check(t, err)
	if a.PDF.NumPages() != 1 || b.PDF.NumPages() != 3 {
		t.Fatal("wrong page count")
	}
	left, err := a.render(0, 1)
	check(t, err)
	right, err := b.render(2, 1)
	check(t, err)
	if left.Rect != right.Rect || !bytes.Equal(left.Pix, right.Pix) {
		t.Fatal("current page doesn't match full export")
	}
}

func TestExcelFailure(t *testing.T) {
	t.Setenv("PDFSTAMP_SOFFICE", filepath.Join(t.TempDir(), "missing"))
	if _, err := findOffice(); err == nil {
		t.Fatal("missing office")
	}
	if _, err := prepareWorkbook(context.Background(), []byte("damaged"), fitWidth); err == nil {
		t.Fatal("accepted bad xlsx")
	}
	if !isWorkbook("Счёт 1.XLsX") || !isWorkbook("x.XLS") || isWorkbook("fake.xlsx.exe") {
		t.Fatal("unexpected format check")
	}
}

func TestExcelUI(t *testing.T) {
	path := os.Getenv("PDFSTAMP_TEST_EXCEL")
	if path == "" {
		t.Skip("set PDFSTAMP_TEST_EXCEL")
	}
	data, err := os.ReadFile(path)
	check(t, err)
	scratch := t.TempDir()
	for _, env := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(env, scratch)
	}
	src := filepath.Join(scratch, "Счёт № 12 100% "+filepath.Ext(path))
	check(t, os.WriteFile(src, data, 0600))
	b := newBench(t, 1)
	defer b.stopImport()
	before, err := loadPDF("examples/invoice.pdf")
	check(t, err)
	b.setDoc(before)
	wait := func() {
		timeout := time.Now().Add(135 * time.Second)
		for b.importing != nil {
			if time.Now().After(timeout) {
				t.Fatal("import stalled")
			}
			time.Sleep(45 * time.Millisecond)
			b.frame()
		}
		b.frame()
		list, err := filepath.Glob(filepath.Join(scratch, "pdfstamp-excel-*"))
		check(t, err)
		if len(list) != 0 {
			t.Fatal("temporary files", list)
		}
	}
	b.open(src)
	// A small workbook may finish before the first progress frame. Use a
	// blocking test converter to make cancellation deterministic.
	b.importing.office = officeChoice{engine: msExcel, native: func(ctx context.Context, dir, name string, mode printMode) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	b.frame()
	b.click(840, 570)
	if b.importing == nil || b.importing.done == nil {
		t.Fatal("missing progress panel")
	}

	b.click(620, 552)
	wait()
	if b.doc != before {
		t.Fatal("cancellation replaced current PDF")
	}
	b.open(src)
	// Exercise manual selection even on machines with no Office installation.
	b.importing.office = officeChoice{engine: libreCalc, calc: filepath.Join(scratch, "no-office")}
	b.frame()
	b.click(720, 298)
	if b.importing.office.engine != builtIn {
		t.Fatal("select built-in converter")
	}
	b.click(840, 570)
	wait()
	if b.doc == before || b.doc.Path != src || !b.doc.canExport() || b.view.paper.Size().X < 1 {
		t.Fatal("could not open workbook")
	}
	if b.gpu != nil {
		b.capture("converted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := convertWorkbook(cancelled, src, fitWidth); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled", err)
	}
}
