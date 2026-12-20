package main

import (
	"testing"

	"gioui.org/io/key"
)

func TestClosePanel(t *testing.T) {
	b := newBench(t, 1.25)
	b.demo()
	b.frame()
	if b.requestClose() {
		t.Fatal("clean document prompted")
	}
	b.pressKey("X", key.ModShortcut)
	if !b.requestClose() || !b.requestClose() {
		t.Fatal("native close bypassed pending confirmation")
	}
	b.frame()
	if b.gpu != nil {
		b.capture("close")
	}
	b.pressKey(key.NameDeleteForward, 0)
	b.click(445, 33)
	if len(b.doc.Items) != 1 || b.closing != closePending {
		t.Fatal("background controls should be blocked")
	}
	b.pressKey(key.NameEscape, 0)
	if b.closing != closeIdle || !b.doc.dirty() {
		t.Fatal("escape lost changes")
	}
	b.requestClose()
	b.frame()
	b.click(750, 450)
	if b.closing != closeIdle {
		t.Fatal("keep editing")
	}
	b.pressKey("Z", key.ModShortcut)
	if b.requestClose() {
		t.Fatal("undo should restore clean document")
	}
	im, err := readImage("examples/stamp.jpg")
	check(t, err)
	b.edit = newPhoto(Asset{Name: "Test", Width: 40}, resize(im, 600))
	b.frame()
	if !b.requestClose() {
		t.Fatal("image editor should prompt")
	}
	b.frame()
	b.click(40, 32)
	b.click(836, 339)
	if b.edit == nil || b.closing != closeIdle {
		t.Fatal("dismissing confirmation closed editor")
	}
	b.requestClose()
	b.frame()
	b.click(530, 450)
	if b.closing != closeApproved || b.requestClose() {
		t.Fatal("approved close prompted again")
	}
}
