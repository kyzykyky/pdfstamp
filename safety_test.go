package main

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidInputs(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "test.pdf")
	check(t, os.WriteFile(file, []byte("not a pdf"), 0600))
	if _, e := loadPDF(file); e == nil {
		t.Fatal("accepted damaged input")
	}
	if _, e := readImage(file); e == nil {
		t.Fatal("accepted non-image")
	}
	if _, e := readLimit(file, 2); e == nil {
		t.Fatal("size limit")
	}
	d, e := loadPDF("examples/invoice.pdf")
	check(t, e)
	d.place(Placement{Img: fixture(t, "stamp"), W: 40 * pt, Opacity: 1})
	d.signed = true
	if e := d.export(file); e == nil {
		t.Fatal("exported signed document")
	}
	b, e := os.ReadFile(file)
	check(t, e)
	if string(b) != "not a pdf" {
		t.Fatal("destination changed")
	}
}
func TestRollback(t *testing.T) {
	dir := t.TempDir()
	l, e := openLibrary(dir)
	check(t, e)
	defer l.db.Close()
	data, e := encodePNG(image.NewNRGBA(image.Rect(0, 0, 10, 10)))
	check(t, e)
	bad, e := json.Marshal(pack{Version: 1, Items: []entry{
		{Name: "Valid", Width: 20, PNG: data},
		{Name: "Duplicate", Width: 20, PNG: data},
		{Name: "Invalid", Width: 20, PNG: []byte("invalid")},
	}})
	check(t, e)
	path := filepath.Join(dir, "test.pdfstamp")
	check(t, os.WriteFile(path, bad, 0600))
	if result, e := l.restore(path); e == nil || result != (importResult{}) {
		t.Fatal("bad archive accepted")
	}
	list, e := l.list()
	check(t, e)
	if len(list) != 0 {
		t.Fatal("partial import")
	}
}
func TestClones(t *testing.T) {
	d, e := loadPDF("examples/invoice.pdf")
	check(t, e)
	p := Placement{Img: fixture(t, "signature"), Name: "First", W: 50 * pt, Pos: point{200, 200}, Opacity: .7}
	d.place(p)
	p.Name = "Second"
	p.Angle = 90
	d.place(p)
	d.layer(false)
	if d.Items[0].Name != "Second" || d.Items[1].Angle != 0 {
		t.Fatal("wrong ordering")
	}
	d.del()
	d.undo(false)
	d.undo(false)
	if d.Items[0].Name != "First" || len(d.Items) != 2 {
		t.Fatal("undo order")
	}
	d.del()
	d.undo(true)
	if len(d.Items) != 1 {
		t.Fatal("stale redo")
	}
}
