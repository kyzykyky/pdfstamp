package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T, name string) *image.NRGBA {
	t.Helper()
	orig, e := readImage("examples/" + name + ".jpg")
	check(t, e)
	ready, e := trim(process(orig, normal))
	check(t, e)
	area, visible := ready.Rect.Dx()*ready.Rect.Dy(), 0
	for i := 3; i < len(ready.Pix); i += 4 {
		if ready.Pix[i] > 40 {
			visible++
		}
	}
	fraction := float64(visible) / float64(area)
	t.Logf("%s %v -> %v, ink %.1f%%", name, orig.Rect, ready.Rect, 100*fraction)
	if ready.Rect.Dx() >= orig.Rect.Dx() || ready.Rect.Dy() >= orig.Rect.Dy() || fraction < .015 || fraction > .48 {
		t.Fatal("incorrect mask or crop")
	}
	if name == "stamp" && math.Abs(float64(ready.Rect.Dx()-ready.Rect.Dy())) > 6 {
		t.Fatal("not round")
	}
	return ready
}

func TestImages(t *testing.T) {
	fixture(t, "stamp")
	fixture(t, "signature")
	empty := image.NewNRGBA(image.Rect(0, 0, 55, 40))
	for i := range empty.Pix {
		empty.Pix[i] = 250
	}
	if _, e := trim(process(empty, normal)); e == nil {
		t.Fatal("accepted blank")
	}
	clear(empty.Pix)
	empty.SetNRGBA(25, 19, color.NRGBA{14, 56, 129, 155})
	got, e := trim(process(empty, neutral))
	check(t, e)
	if got.Rect.Dx() != 1 || got.NRGBAAt(0, 0).A != 155 {
		t.Fatal("alpha")
	}
	erase(got, image.Pt(0, 0), 3)
	if _, e = trim(got); e == nil {
		t.Fatal("eraser")
	}
}
func TestLibrary(t *testing.T) {
	home := t.TempDir()
	l, e := openLibrary(home)
	check(t, e)
	im := fixture(t, "stamp")
	a, e := l.save(Asset{Name: "ТОО Альфа", Width: 40}, im)
	check(t, e)
	sig := fixture(t, "signature")
	b, e := l.save(Asset{Name: "Подпись", Width: 52}, sig)
	check(t, e)
	check(t, l.used(a.ID))
	check(t, l.db.Close())
	l, e = openLibrary(home)
	check(t, e)
	defer l.db.Close()
	all, e := l.list()
	check(t, e)
	if len(all) != 2 || filter(all, "", libraryOrder{}, time.Now())[0].ID != a.ID || len(filter(all, "аЛьФ", libraryOrder{sort: byName}, time.Now())) != 1 {
		t.Fatal("history or search")
	}
	data, e := l.load(a.ID)
	check(t, e)
	if !bytes.Equal(data.Pix, im.Pix) {
		t.Fatal("lost image")
	}
	b.Name = "Новая"
	_, e = l.save(b, sig)
	check(t, e)
	backup := filepath.Join(home, "copy.pdfstamp")
	check(t, l.backup(backup))
	check(t, l.remove(b.ID))
	if _, e = l.load(b.ID); e == nil {
		t.Fatal("did not delete")
	}
	result, e := l.restore(backup)
	check(t, e)
	all, e = l.list()
	check(t, e)
	if result != (importResult{added: 1, skipped: 1}) || len(all) != 2 || len(filter(all, "нов", libraryOrder{}, time.Now())) != 1 {
		t.Fatal("archive", result)
	}
	result, e = l.restore(backup)
	check(t, e)
	if result != (importResult{skipped: 2}) {
		t.Fatal("repeat import", result)
	}
}
func TestImportDuplicates(t *testing.T) {
	dir := t.TempDir()
	l, err := openLibrary(dir)
	check(t, err)
	defer l.db.Close()

	// The local version has been renamed and has its own width and history.
	im := image.NewNRGBA(image.Rect(0, 0, 70, 30))
	im.SetNRGBA(11, 4, color.NRGBA{B: 120, A: 210})
	local, err := l.save(Asset{Name: "Моя печать", Width: 39}, im)
	check(t, err)
	check(t, l.used(local.ID))
	before, err := l.list()
	check(t, err)

	var raw bytes.Buffer
	check(t, (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&raw, im))
	original, err := encodePNG(im)
	check(t, err)
	if bytes.Equal(raw.Bytes(), original) {
		t.Fatal("expected a differently encoded PNG")
	}
	// Two distinct pictures can have the same name and the same dimensions.
	im.SetNRGBA(11, 4, color.NRGBA{B: 120, A: 209})
	second, err := encodePNG(im)
	check(t, err)
	items := []entry{
		{Name: "Печать у коллеги", Width: 52, PNG: raw.Bytes(), Count: 99},
		{Name: local.Name, Width: local.Width, PNG: second, Count: 5},
		{Name: "Ещё одна копия", Width: 30, PNG: second, Count: 8},
		{Name: local.Name, Width: 39, PNG: original},
	}
	archive := filepath.Join(dir, "old.pdfstamp")
	data, err := json.Marshal(pack{Version: 1, Items: items})
	check(t, err)
	check(t, os.WriteFile(archive, data, 0600))
	for _, want := range []importResult{{added: 1, skipped: 3}, {skipped: 4}} {
		got, err := l.restore(archive)
		check(t, err)
		if got != want {
			t.Fatalf("import result %+v, expected %+v", got, want)
		}
		all, err := l.list()
		check(t, err)
		if len(all) != 2 || !reflect.DeepEqual(all[0], before[0]) {
			t.Fatal("existing entry changed or duplicate added")
		}
		if all[1].Name != local.Name || all[1].Width != local.Width || all[1].Count != 5 {
			t.Fatal("first new entry did not win")
		}
		gotImage, err := l.load(all[1].ID)
		check(t, err)
		if !bytes.Equal(gotImage.Pix, im.Pix) {
			t.Fatal("lost the distinct image")
		}
	}
}

func TestExport(t *testing.T) {
	d, e := loadPDF("examples/invoice.pdf")
	check(t, e)
	sig, stamp := fixture(t, "signature"), fixture(t, "stamp")
	out := t.TempDir()
	if os.Getenv("PDFSTAMP_EXAMPLES") == "1" {
		out = "output/pdf"
		check(t, os.MkdirAll(out, 0755))
	}
	for _, p := range []Placement{
		{Img: sig, Pos: point{232, 612}, W: 47 * pt, Angle: 3, Opacity: 1},
		{Img: stamp, Pos: point{456, 621}, W: 40 * pt, Angle: -12, Opacity: 1},
	} {
		d.place(p)
	}
	d.Page = 1
	d.place(Placement{Img: stamp, Pos: point{550, 432}, W: 40 * pt, Opacity: .92})
	d.Page = 2
	d.place(Placement{Img: stamp, Pos: point{510, 367}, W: 40 * pt, Angle: 17, Opacity: .85})
	d.undo(false)
	if len(d.Items) != 3 {
		t.Fatal("undo")
	}
	d.undo(true)
	if !d.dirty() || len(d.Items) != 4 {
		t.Fatal("redo")
	}
	if e = d.export(d.Path); e == nil {
		t.Fatal("source overwritten")
	}
	file := filepath.Join(out, "invoice-stamped.pdf")
	check(t, d.export(file))
	if d.dirty() {
		t.Fatal("export state")
	}
	exported, e := loadPDF(file)
	check(t, e)
	if exported.PDF.NumPages() != 3 {
		t.Fatal("page count")
	}
	for n := range 3 {
		a, e := d.render(n, 1.6)
		check(t, e)
		b, e := exported.render(n, 1.6)
		check(t, e)
		if a.Rect != b.Rect {
			t.Fatal("changed page size")
		}
		var changes int
		for y := 0; y < b.Rect.Dy(); y++ {
			for x := 0; x < b.Rect.Dx(); x++ {
				if a.RGBAAt(x, y) == b.RGBAAt(x, y) {
					continue
				}
				changes++
				within := false
				for _, p := range d.Items {
					if p.Page != n {
						continue
					}
					local := (point{float64(x) / 1.6, float64(y) / 1.6}).sub(p.Pos).rot(-p.Angle)
					sz := p.size().mul(.5)
					if math.Abs(local.X) < sz.X+2 && math.Abs(local.Y) < sz.Y+2 {
						within = true
					}
				}
				if !within {
					t.Fatalf("page %d changed outside stamp at %d %d", n, x, y)
				}
			}
		}
		t.Log("page", n+1, "changed pixels", changes)
		if changes < 800 {
			t.Fatal("no image")
		}
	}
	if os.Getenv("PDFSTAMP_EXAMPLES") == "1" {
		for i, v := range []*image.NRGBA{sig, stamp} {
			b, e := encodePNG(v)
			check(t, e)
			check(t, writeSafe(filepath.Join(out, []string{"signature", "stamp"}[i]+".png"), b))
		}
	}
}
func TestExternal(t *testing.T) {
	file := os.Getenv("PDFSTAMP_TEST_PDF")
	if file == "" {
		t.Skip("optional external PDF")
	}
	d, e := loadPDF(file)
	check(t, e)
	sz, e := d.size(0)
	check(t, e)
	d.place(Placement{Img: fixture(t, "stamp"), W: 40 * pt, Pos: sz.mul(.5), Opacity: .92})
	path := filepath.Join(t.TempDir(), "external.pdf")
	check(t, d.export(path))
	changed, e := loadPDF(path)
	check(t, e)
	a, e := d.render(0, 1.5)
	check(t, e)
	b, e := changed.render(0, 1.5)
	check(t, e)
	if a.Rect != b.Rect || bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("expected changed image with original dimensions")
	}
}
func TestScanInputs(t *testing.T) {
	dir := os.Getenv("PDFSTAMP_SCANS")
	if dir == "" {
		t.Skip("optional real JPEGs")
	}
	for _, name := range []string{"signature-real", "stamp-real"} {
		path := filepath.Join(dir, name+".jpg")
		im, e := readImage(path)
		check(t, e)
		result, e := trim(process(im, normal))
		check(t, e)
		clear, ink := 0, 0
		for i := 3; i < len(result.Pix); i += 4 {
			if result.Pix[i] < 8 {
				clear++
			}
			if result.Pix[i] > 65 {
				ink++
			}
		}
		t.Logf("%s %v -> %v, transparent %d, ink %d", name, im.Rect, result.Rect, clear, ink)
		if ink < 200 || clear < 1000 {
			t.Fatal("unexpected result")
		}
		opt := normal
		opt.Tone = 1
		if name == "signature-real" {
			opt.Tone = 2
		}
		cleaned := process(im, opt)
		if _, e := trim(cleaned); e != nil {
			t.Fatal(e)
		}
		for suffix, v := range map[string]*image.NRGBA{"-input": im, "-preview": result, "-ink": cleaned} {
			bg := image.NewRGBA(v.Bounds())
			draw.Draw(bg, v.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(bg, v.Bounds(), v, image.Point{}, draw.Over)
			b, e := encodePNG(resize(bg, 760))
			check(t, e)
			check(t, writeSafe(filepath.Join(dir, name+suffix+".png"), b))
		}
	}
}
func TestGeometry(t *testing.T) {
	b := Placement{Img: image.NewNRGBA(image.Rect(0, 0, 20, 60)), W: 600, Pos: point{-30, 1100}, Angle: 47, Opacity: 1}
	sz := point{612, 792}
	b.fit(sz)
	half := b.extent().mul(.5)
	if b.Pos.X-half.X < -0.01 || b.Pos.Y+half.Y > 792.01 {
		t.Fatal("bounds")
	}
	for _, a := range []float64{-82, -30, 18, 359} {
		if (point{3, 7}).rot(a).rot(-a).sub(point{3, 7}).len() > 1e-9 {
			t.Fatal("inverse rotation")
		}
	}
}
