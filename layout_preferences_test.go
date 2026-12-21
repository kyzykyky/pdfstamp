package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

func TestAutosavePreference(t *testing.T) {
	b := newBench(t, 1.25)
	if !b.lib.autosave {
		t.Fatal("default")
	}
	b.frame()
	b.click(185, 130)
	b.click(28, 739)
	if b.lib.autosave {
		t.Fatal("disable")
	}
	dir := filepath.Dir(b.lib.path)
	check(t, b.lib.db.Close())
	l, err := openLibrary(dir)
	check(t, err)
	defer l.db.Close()
	b.lib = l
	if l.autosave {
		t.Fatal("disabled preference lost")
	}
	b.open("examples/invoice.pdf")
	d := b.doc
	d.dirt = map[int]int{0: 22}
	b.frame()
	if !b.requestClose() {
		t.Fatal("no warning on manual changes")
	}
	b.frame()
	b.pressKey(key.NameEscape, 0)
	rows, err := l.layouts()
	check(t, err)
	if len(rows) != 0 {
		t.Fatal("saved while disabled")
	}
	if b.gpu != nil {
		b.capture("autosave-off")
	}
	b.click(110, 739)
	if !l.autosave || len(b.layouts) != 1 || d.session.id == "" {
		t.Fatal("enable", b.prompt)
	}
	id := d.session.id
	b.click(45, 739)
	d.dirt[0] = 67
	d.session.due = time.Now().Add(-time.Second)
	b.frame()
	if !b.flushLayout() || !b.unsaved() {
		t.Fatal("manual mode")
	}
	stored, err := l.loadLayout(id)
	check(t, err)
	if stored.dirt[0] != 22 {
		t.Fatal("updated paused layout")
	}
	b.open("examples/invoice.pdf")
	if b.prompt == nil {
		t.Fatal("missing switch prompt")
	}
	b.pressKey(key.NameEscape, 0)
	b.click(40, 739)
	stored, err = l.loadLayout(id)
	check(t, err)
	if stored.dirt[0] != 67 || b.unsaved() {
		t.Fatal("resume")
	}
}

func TestClearLayouts(t *testing.T) {
	b := newBench(t, 1)
	dir := t.TempDir()
	data, err := os.ReadFile("examples/invoice.pdf")
	check(t, err)
	for _, name := range []string{"Апрель.pdf", "Май.pdf", "Июнь.pdf"} {
		path := filepath.Join(dir, name)
		check(t, os.WriteFile(path, data, 0600))
		b.open(path)
	}
	a, err := b.lib.save(Asset{Name: "stamp", Width: 40}, fixture(t, "stamp"))
	check(t, err)
	b.insert(a, nil)
	b.frame()
	b.click(180, 130)
	if len(b.layouts) != 3 {
		t.Fatal("expected three layouts")
	}
	if b.gpu != nil {
		b.draw(b.windowFrame)
		b.capture("layout-footer")
		b.frame()
	}
	b.layoutSearch.SetText("май")
	b.layoutOrder.period = older30
	b.frame()
	b.click(223, 740)
	if b.prompt == nil || !strings.Contains(b.prompt.body, "(3)") {
		t.Fatal("confirmation count")
	}
	if b.gpu != nil {
		b.capture("clear-layouts")
	}
	b.pressKey(key.NameEscape, 0)
	rows, err := b.lib.layouts()
	check(t, err)
	if len(rows) != 3 || b.doc == nil {
		t.Fatal("cancel")
	}
	b.click(222, 738)
	b.click(740, 476)
	b.frame()
	rows, err = b.lib.layouts()
	check(t, err)
	if len(rows) != 0 || len(b.layouts) != 0 || b.doc != nil {
		t.Fatal("not cleared", b.prompt)
	}
	if _, err := os.Stat(b.lib.layoutsPath()); !os.IsNotExist(err) {
		t.Fatal("store still on disk")
	}
	_, err = b.lib.load(a.ID)
	check(t, err)
	path := filepath.Join(dir, "Май.pdf")
	got, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(got, data) {
		t.Fatal("source modified")
	}
	b.click(222, 738)
	if b.prompt != nil {
		t.Fatal("empty library clear")
	}
	b.open(path)
	if len(b.layouts) != 1 {
		t.Fatal("autosave after clear")
	}
}
