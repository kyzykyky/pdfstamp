package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"
)

func (b *benchUI) waitDir() {
	b.t.Helper()
	if b.picker == nil {
		b.t.Fatal("no picker")
	}
	deadline := time.Now().Add(3 * time.Second)
	for b.picker.loading != nil {
		if time.Now().After(deadline) {
			b.t.Fatal("directory timeout")
		}
		b.frame()
		time.Sleep(time.Millisecond)
	}
	b.frame()
}

func TestPickFiles(t *testing.T) {
	b := newBench(t, 1)
	b.lastDir = t.TempDir()
	dir := b.lastDir
	check(t, os.Mkdir(filepath.Join(dir, "Документы"), 0755))
	for _, name := range []string{"invoice.pdf", "signature.jpg", "stamp.jpg"} {
		data, err := samples.ReadFile("examples/" + name)
		check(t, err)
		check(t, os.WriteFile(filepath.Join(dir, name), data, 0600))
	}
	b.frame()
	b.pressKey("O", key.ModShortcut)
	b.waitDir()
	if len(b.picker.entries) != 2 || !b.picker.entries[0].dir {
		t.Fatal("document filter")
	}
	b.click(550, 290)
	if b.picker.name.Text() != "invoice.pdf" {
		t.Fatal("file selection", b.picker.name.Text())
	}
	b.click(938, 640)
	if b.doc == nil || b.picker != nil {
		t.Fatal("open")
	}
	b.addPhoto()
	b.waitDir()
	if len(b.picker.entries) != 3 {
		t.Fatal("image filter")
	}
	b.click(550, 326)
	b.click(938, 640)
	if b.edit == nil {
		t.Fatal("image open")
	}
	b.click(1100, 32)
	if b.edit != nil || len(b.doc.Items) != 1 {
		t.Fatal("image insert")
	}
	b.pressKey("S", key.ModShortcut)
	b.waitDir()
	if b.gpu != nil {
		b.capture("picker")
	}
	b.picker.name.SetText("Копия")
	b.click(938, 640)
	path := filepath.Join(dir, "Копия.pdf")
	if b.doc.dirty() {
		t.Fatal("not saved")
	}
	_, err := loadPDF(path)
	check(t, err)
	b.export()
	b.waitDir()
	b.picker.name.SetText("Копия.pdf")
	b.click(938, 640)
	if b.prompt == nil {
		t.Fatal("overwrite without confirmation")
	}
	if b.gpu != nil {
		b.capture("overwrite")
	}
	b.pressKey(key.NameEscape, 0)
	if b.picker == nil || b.picker.name.Text() != "Копия.pdf" || b.prompt != nil {
		t.Fatal("lost name")
	}
	b.click(938, 640)
	b.click(780, 477)
	if b.prompt != nil || b.picker != nil {
		t.Fatal("overwrite not accepted")
	}
	b.open("")
	b.waitDir()
	b.picker.name.SetText("missing.pdf")
	b.pressKey(key.NameReturn, 0)
	if b.prompt == nil {
		t.Fatal("missing file error")
	}
	b.pressKey(key.NameEscape, 0)
	b.pressKey(key.NameEscape, 0)
	if b.picker != nil || b.doc == nil {
		t.Fatal("escape")
	}
}

func TestPropertyInput(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	b.frame()
	before := *b.doc.current()
	count := len(b.doc.past)
	b.click(1132, 163)
	ed := &b.props.fields[0]
	for _, v := range []string{"5", "52", "52,", "52,5"} {
		b.router.Queue(key.EditEvent{Range: key.Range{End: ed.Len()}, Text: v})
		b.frame()
	}
	if got := b.doc.current().W / pt; mathAbs(got-52.5) > .001 || len(b.doc.past) != count+1 {
		t.Fatal("live width", got, ed.Text(), len(b.doc.past))
	}
	b.pressKey(key.NameReturn, 0)
	b.pressKey("Z", key.ModShortcut)
	if *b.doc.current() != before {
		t.Fatal("undo input")
	}
}

func TestPickerNavigation(t *testing.T) {
	b := newBench(t, 1.25)
	root := t.TempDir()
	b.lastDir = root
	b.open("")
	b.waitDir()
	b.click(1000, 202)
	if !b.picker.creating {
		t.Fatal("new folder")
	}
	b.picker.folder.SetText("Счета")
	b.pressKey(key.NameReturn, 0)
	b.waitDir()
	if b.picker.dir != filepath.Join(root, "Счета") {
		t.Fatal("create folder", b.picker.dir)
	}
	b.click(430, 202)
	b.waitDir()
	if b.picker.dir != root {
		t.Fatal("parent")
	}
	b.click(590, 200)
	b.picker.address.SetText(filepath.Join(root, "Счета"))
	b.pressKey(key.NameReturn, 0)
	b.waitDir()
	if b.picker.dir != filepath.Join(root, "Счета") {
		t.Fatal("path enter")
	}
	b.pressKey(key.NameEscape, 0)
	if b.picker != nil {
		t.Fatal("escape in path")
	}
}
