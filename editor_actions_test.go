package main

import (
	"bytes"
	"image"
	"math"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func (b *benchUI) pressKey(k key.Name, mods key.Modifiers) {
	b.router.Queue(key.Event{Name: k, State: key.Press, Modifiers: mods})
	b.frame()
	b.router.Queue(key.Event{Name: k, State: key.Release, Modifiers: mods})
	b.frame()
}

func TestPhotoDragAndHistory(t *testing.T) {
	b := newBench(t, 1.25)
	im, err := readImage("examples/stamp.jpg")
	check(t, err)
	p := newPhoto(Asset{Name: "Test", Width: 40}, resize(im, 600))
	b.edit = p
	b.frame()
	initial := p.state()
	// Simulate a captured Windows move delivered at a stale position while
	// the native cursor is in physical client pixels on a 125% display.
	end := point{688, 604}
	b.mousePosition = func() (image.Point, bool) {
		return image.Pt(int(end.X*b.dp), int(end.Y*b.dp)), true
	}
	b.queue(pointer.Press, point{200, 220}, 1)
	b.frame()
	b.queue(pointer.Move, point{440, 350}, 1)
	b.frame()
	if !p.drag {
		t.Fatal("not dragging")
	}
	start, last := p.start, p.last
	b.queue(pointer.Release, end, 1)
	b.frame()
	if p.last.sub(last).len() > .01 || p.src.Rect.Dx() != int(last.X)-int(start.X) || p.src.Rect.Dy() != int(last.Y)-int(start.Y) {
		t.Fatal("preview differs from crop", start, last, p.last, p.src.Rect)
	}
	b.mousePosition = nil
	crop := p.state()
	b.pressKey("Z", key.ModShortcut)
	if p.state() != initial {
		t.Fatal("undo crop")
	}
	b.click(751, 32)
	if p.state() != crop {
		t.Fatal("repeat crop")
	}
	b.pressKey("E", 0)
	if !p.eraseMode {
		t.Fatal("eraser shortcut")
	}
	old := bytes.Clone(p.src.Pix)
	b.queue(pointer.Press, point{385, 391}, 1)
	b.frame()
	for i := 0; i < 5; i++ {
		b.queue(pointer.Move, point{400 + float64(i)*20, 391}, 1)
		b.frame()
	}
	b.queue(pointer.Release, point{500, 391}, 1)
	b.frame()
	erased := p.state()
	if bytes.Equal(old, p.src.Pix) || len(p.history.past) != 2 {
		t.Fatal("stroke did not create exactly one undo step")
	}
	b.click(710, 32)
	if !bytes.Equal(old, p.src.Pix) {
		t.Fatal("eraser undo lost pixels")
	}
	b.pressKey("Z", key.ModShortcut|key.ModShift)
	if p.state() != erased {
		t.Fatal("redo stroke")
	}
	b.click(1060, 552)
	if p.src != erased.src || p.opts != neutral || !bytes.Equal(p.preview.Pix, p.src.Pix) {
		t.Fatal("reset altered crop or eraser")
	}
	b.pressKey("Z", key.ModShortcut)
	if p.state() != erased {
		t.Fatal("undo reset")
	}
	b.queue(pointer.Press, point{993, 388}, 1)
	b.frame()
	b.queue(pointer.Move, point{1102, 388}, 1)
	b.frame()
	b.queue(pointer.Release, point{1102, 388}, 1)
	b.frame()
	if math.Abs(float64(p.strength.Value-erased.strength)) < .01 || len(p.history.future) != 0 {
		t.Fatal("slider edit or redo invalidation")
	}
	b.pressKey("Z", key.ModShortcut)
	if p.state() != erased {
		t.Fatal("slider did not undo in a single step")
	}
}

func TestDocumentShortcuts(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	b.frame()
	d := b.doc
	original := *d.current()
	b.pressKey("X", key.ModShortcut)
	if len(d.Items) != 1 || b.clipboard == nil || *b.clipboard != original {
		t.Fatal("cut")
	}
	b.pressKey("V", key.ModShortcut)
	if len(d.Items) != 2 || d.current().Img != original.Img {
		t.Fatal("paste")
	}
	b.pressKey("Z", key.ModShortcut)
	if len(d.Items) != 1 {
		t.Fatal("undo")
	}
	b.pressKey("Y", key.ModShortcut)
	if len(d.Items) != 2 {
		t.Fatal("redo")
	}
	b.pressKey(key.NameF1, 0)
	b.pressKey(key.NameDeleteForward, 0)
	if !b.showKeys || len(d.Items) != 2 {
		t.Fatal("help did not block input")
	}
	b.pressKey(key.NameEscape, 0)
	if b.showKeys {
		t.Fatal("help still visible")
	}
	b.click(104, 195)
	b.pressKey("X", key.ModShortcut)
	if len(d.Items) != 2 {
		t.Fatal("cut escaped text field")
	}
}
