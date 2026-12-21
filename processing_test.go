package main

import (
	"bytes"
	"encoding/json"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"testing"
)

func TestReopenFiltersAndTuneCopy(t *testing.T) {
	b := newBench(t, 1)
	b.demo()
	im, err := readImage("examples/stamp.jpg")
	check(t, err)
	b.edit = newPhoto(Asset{Name: "Test", Width: 40}, resize(im, 500))
	b.frame()
	b.click(1010, 288)
	b.click(1020, 338)
	b.click(1110, 388)
	b.click(1000, 438)
	b.click(1030, 488)
	dirt, blur := b.edit.appliedDirt, b.edit.appliedBlur
	if dirt == 0 || blur == 0 {
		t.Fatal("missing editor effects")
	}
	if b.gpu != nil {
		b.capture("editor-filters")
	}
	opts := b.edit.opts
	original := b.edit.src
	b.click(1100, 32)
	a := b.assets[0]
	saved, err := b.lib.load(a.ID)
	check(t, err)
	b.editAsset(a)
	b.frame()
	if b.edit.opts != opts || b.edit.appliedDirt != dirt || b.edit.appliedBlur != blur || !bytes.Equal(b.edit.src.Pix, original.Pix) {
		t.Fatal("lost source or settings")
	}

	b.click(868, 32)
	again, err := b.lib.load(a.ID)
	check(t, err)
	if !bytes.Equal(saved.Pix, again.Pix) {
		t.Fatal("processed twice")
	}
	b.insert(b.assets[0], &point{110, 190})
	b.frame()
	d := b.doc
	first := d.Items[len(d.Items)-2]
	before := *d.current()
	if before.Dirt != dirt || before.Blur != blur || !bytes.Equal(before.inkKey().render().Pix, saved.Pix) {
		t.Fatal("insert changed texture")
	}
	export := func() []byte {
		data, err := d.pdfBytes(false)
		check(t, err)
		pdf, err := parsePDF("test.pdf", data)
		check(t, err)
		page, err := pdf.render(0, 1)
		check(t, err)
		return page.Pix
	}
	plain := export()
	b.click(1171, 122)
	n := len(d.past)
	b.queue(pointer.Press, point{1070, 216}, 1)
	b.frame()
	b.queue(pointer.Move, point{1130, 216}, 1)
	b.frame()
	b.queue(pointer.Release, point{1190, 216}, 1)
	b.frame()
	if d.current().filters.Clean <= opts.Clean || len(d.past) != n+1 {
		t.Fatal("clean slider", d.current().filters, len(d.past)-n)
	}
	b.pressKey("Z", key.ModShortcut)
	if *d.current() != before {
		t.Fatal("undo")
	}
	b.pressKey("Y", key.ModShortcut)
	b.click(1150, 268)
	b.click(1050, 320)
	v := *d.current()
	if v.filters.Noise == opts.Noise || v.filters.Strength == opts.Strength || v.size() != before.size() || v.Pos != before.Pos {
		t.Fatal("local processing", v.filters)
	}
	if first != d.Items[len(d.Items)-2] || !bytes.Equal(first.Img.Pix, saved.Pix) || bytes.Equal(plain, export()) {
		t.Fatal("copy or export")
	}
	if b.gpu != nil {
		b.frame()
		b.capture("local-filters")
	}
	b.click(1120, 372)
	b.click(1130, 424)
	v = *d.current()
	b.click(1105, 495)
	if d.current().filters != neutral || d.current().Dirt != 0 || d.current().Blur != 0 || d.current().Pos != before.Pos {
		t.Fatal("canvas reset")
	}
	b.pressKey("Z", key.ModShortcut)
	if *d.current() != v {
		t.Fatal("undo reset")
	}
	b.pressKey("Y", key.ModShortcut)
	expected := resize(before.source.src.SubImage(before.source.Crop), 2400)
	if !bytes.Equal(d.current().inkKey().render().Pix, expected.Pix) {
		t.Fatal("paper lost")
	}
	b.pressKey("Z", key.ModShortcut)
	for i := 0; i < 6 && *d.current() != before && len(d.past) > n; i++ {
		b.pressKey("Z", key.ModShortcut)
	}
	if *d.current() != before || !bytes.Equal(plain, export()) {
		t.Fatal("reset")
	}
	b.editAsset(b.assets[0])
	b.frame()
	if b.edit.opts != opts {
		t.Fatal("changed library")
	}
}

func TestLegacyFilters(t *testing.T) {
	b := newBench(t, 1)
	im := fixture(t, "signature")
	a, err := b.lib.save(Asset{Name: "Legacy", Width: 40}, im)
	check(t, err)
	b.editAsset(a)
	b.frame()

	if !bytes.Equal(b.edit.preview.Pix, im.Pix) {
		t.Fatal("legacy changed on enabling")
	}

	b.click(1060, 288)
	if b.edit.opts.Clean == 0 || bytes.Equal(b.edit.preview.Pix, im.Pix) {
		t.Fatal("legacy slider disabled")
	}
	b.click(865, 32)
	b.editAsset(b.assets[0])
	b.frame()
	if !bytes.Equal(b.edit.src.Pix, im.Pix) {
		t.Fatal("legacy edit lost")
	}
}

func TestNeutralFilters(t *testing.T) {
	var opts settings
	check(t, json.Unmarshal([]byte(`{"Raw":true,"Clean":25,"Noise":7,"Tone":2,"Strength":155}`), &opts))
	if opts != neutral {
		t.Fatal("legacy raw", opts)
	}
	im, err := readImage("examples/signature.jpg")
	check(t, err)
	if !bytes.Equal(filtered(im, neutral, false).Pix, im.Pix) {
		t.Fatal("neutral changed image")
	}
	if !filtered(im, settings{Noise: 4, Strength: 130}, false).Opaque() {
		t.Fatal("zero removal lost paper")
	}
}
