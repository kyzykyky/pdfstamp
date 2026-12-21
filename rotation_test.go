package main

import (
	"bytes"
	"testing"

	"gioui.org/io/key"
)

func TestPhotoRotation(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	original, err := readImage("examples/signature.jpg")
	check(t, err)
	b.edit = newPhoto(Asset{Name: "Подпись", Width: 50}, orient(original, 8))
	b.frame()
	p := b.edit
	initial := p.state()
	b.click(470, 97)
	if p.src.Rect != original.Rect || !bytes.Equal(p.src.Pix, original.Pix) {
		t.Fatal("clockwise quarter turn")
	}
	if len(p.history.past) != 1 || len(b.assets) != 0 {
		t.Fatal("premature save or history")
	}
	b.pressKey("Z", key.ModShortcut)
	if p.state() != initial {
		t.Fatal("undo rotation")
	}
	b.pressKey("Y", key.ModShortcut)
	if !bytes.Equal(p.src.Pix, original.Pix) {
		t.Fatal("redo rotation")
	}
	if b.gpu != nil {
		b.draw(b.windowFrame)
		b.capture("rotation")
		b.frame()
	}
	b.click(1100, 32)
	if b.edit != nil || len(b.assets) != 1 {
		t.Fatal("save and insert")
	}
	placed := b.doc.current().Img
	saved, err := b.lib.load(b.assets[0].ID)
	check(t, err)
	if saved.Rect.Dx() <= saved.Rect.Dy() || !bytes.Equal(placed.Pix, saved.Pix) {
		t.Fatal("incorrect inserted orientation")
	}
	id := b.assets[0].ID
	b.editAsset(b.assets[0])
	b.frame()
	b.edit.name.SetText("Повернутая подпись")
	b.click(319, 97)
	want := orient(original, 8)
	b.click(866, 32)
	if len(b.assets) != 1 || b.assets[0].Name != "Повернутая подпись" || b.assets[0].ID != id {
		t.Fatal("rename in place")
	}
	b.editAsset(b.assets[0])
	b.frame()
	if b.edit.src.Rect != want.Rect || !bytes.Equal(b.edit.src.Pix, want.Pix) {
		t.Fatal("rotation did not persist")
	}
	if !bytes.Equal(placed.Pix, saved.Pix) {
		t.Fatal("changed previously placed image")
	}
}
