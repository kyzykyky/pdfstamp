package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/timzifer/cera"
	"image"
	"image/color"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const pt = 72.0 / 25.4
const rad = math.Pi / 180

type point struct{ X, Y float64 }

func (p point) add(b point) point   { return point{p.X + b.X, p.Y + b.Y} }
func (p point) sub(b point) point   { return point{p.X - b.X, p.Y - b.Y} }
func (p point) mul(k float64) point { return point{p.X * k, p.Y * k} }
func (p point) len() float64        { return math.Hypot(p.X, p.Y) }
func (p point) rot(angle float64) point {
	s, c := math.Sincos(angle * rad)
	return point{p.X*c - p.Y*s, p.X*s + p.Y*c}
}
func angle(a float64) float64       { return a - 360*math.Floor((a+180)/360) }
func clamp(v, a, b float64) float64 { return max(a, min(v, b)) }

// Positions denote centres, in points measured from the displayed top left.
// Images are immutable and shared between placements and history entries.
type Placement struct {
	order             int
	ID, Name          string
	Img               *image.NRGBA
	Page              int
	Pos               point
	W, Angle, Opacity float64
	Dirt, Blur        int
	source            *editSource
	filters           settings
}

func (p Placement) size() point {
	return point{p.W, p.W * float64(p.Img.Rect.Dy()) / float64(p.Img.Rect.Dx())}
}
func (p Placement) extent() point {
	s := p.size()
	si, co := math.Sincos(p.Angle * rad)
	return point{math.Abs(s.X*co) + math.Abs(s.Y*si), math.Abs(s.X*si) + math.Abs(s.Y*co)}
}
func (p *Placement) fit(page point) {
	p.Angle = angle(p.Angle)
	p.Opacity = clamp(p.Opacity, .01, 1)
	p.W = max(p.W, pt)
	e := p.extent()
	p.W *= min(1, page.X/e.X, page.Y/e.Y)
	e = p.extent().mul(.5)
	p.Pos = point{clamp(p.Pos.X, e.X, page.X-e.X), clamp(p.Pos.Y, e.Y, page.Y-e.Y)}
}

type snapshot struct {
	dirt           map[int]int
	Items          []Placement
	Selected, Page int
}
type Document struct {
	pdfData, book []byte
	session       layoutSession
	PDF           *cera.Document
	Path          string
	signed        bool
	snapshot
	past, future []snapshot
	saved        []Placement
	savedDirt    map[int]int
	nextOrder    int
}

func loadPDF(path string) (*Document, error) {
	data, err := readLimit(path, 256<<20)
	if err != nil {
		return nil, err
	}
	return parsePDF(path, data)
}
func parsePDF(path string, data []byte) (*Document, error) {
	pdf, err := cera.Open(data)
	if err != nil {
		return nil, fmt.Errorf(tr.readPDF, err)
	}
	if pdf.NumPages() == 0 {
		return nil, errors.New(tr.noPages)
	}
	d := &Document{PDF: pdf, pdfData: data, Path: path, signed: len(pdf.Signatures()) > 0, snapshot: snapshot{Selected: -1}}
	_, err = d.size(0)
	return d, err
}
func (d *Document) size(n int) (point, error) {
	p, e := d.PDF.Page(n)
	if e != nil {
		return point{}, e
	}
	w, h := p.Size()
	if !(w > 0 && h > 0 && w < 1e7 && h < 1e7) {
		return point{}, errors.New(tr.invalidPageSize)
	}
	return point{w, h}, nil
}
func (d *Document) render(n int, scale float64) (*image.RGBA, error) {
	size, err := d.size(n)
	if err != nil {
		return nil, err
	}
	p, err := d.PDF.Page(n)
	if err != nil {
		return nil, err
	}
	defer p.Release()
	scale = min(scale, 4096/max(size.X, size.Y), math.Sqrt(10500000/(size.X*size.Y)))
	img := image.NewRGBA(p.Bounds(scale))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = p.Render(ctx, img, cera.RenderOptions{Scale: scale, Background: color.RGBA{255, 255, 255, 255}})
	return img, err
}
func (d *Document) current() *Placement {
	if d == nil || d.Selected < 0 || d.Selected >= len(d.Items) || d.Items[d.Selected].Page != d.Page {
		return nil
	}
	return &d.Items[d.Selected]
}
func (d *Document) dirty() bool {
	return d != nil && (!slices.Equal(d.Items, d.saved) || !maps.Equal(d.dirt, d.savedDirt))
}
func (d *Document) copyState() snapshot {
	return snapshot{Items: slices.Clone(d.Items), Selected: d.Selected, Page: d.Page, dirt: maps.Clone(d.dirt)}
}
func (d *Document) record(before snapshot) {
	if slices.Equal(before.Items, d.Items) && maps.Equal(before.dirt, d.dirt) {
		return
	}
	if len(d.past) >= 64 {
		d.past = append([]snapshot(nil), d.past[1:]...)
	}
	d.past = append(d.past, before)
	d.future = nil
}
func (d *Document) undo(redo bool) {
	from, to := &d.past, &d.future
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	*to = append(*to, d.copyState())
	n := len(*from) - 1
	d.snapshot = (*from)[n]
	(*from)[n] = snapshot{}
	*from = (*from)[:n]
}
func (d *Document) place(p Placement) {
	sz, e := d.size(d.Page)
	if e != nil {
		return
	}
	before := d.copyState()
	d.nextOrder++
	p.order = d.nextOrder
	p.Page = d.Page
	p.fit(sz)
	d.Selected = len(d.Items)
	d.Items = append(d.Items, p)
	d.record(before)
}
func (d *Document) del() {
	if d.current() != nil {
		d.removeAt(d.Selected)
	}
}
func (d *Document) removeAt(i int) {
	if i < 0 || i >= len(d.Items) {
		return
	}
	before := d.copyState()
	d.Items = slices.Delete(d.Items, i, i+1)
	d.Selected = -1
	d.record(before)
}
func (d *Document) layer(up bool) {
	if d.current() == nil {
		return
	}
	before := d.copyState()
	p := *d.current()
	d.Items = slices.Delete(d.Items, d.Selected, d.Selected+1)
	d.Selected = 0
	if up {
		d.Selected = len(d.Items)
	}
	d.Items = slices.Insert(d.Items, d.Selected, p)
	d.record(before)
}
func (d *Document) export(path string) error {
	return d.savePDF(path, false)
}
func (d *Document) canExport() bool {
	return d != nil && !d.signed && (len(d.Items) > 0 || len(d.dirt) > 0 || isWorkbook(d.Path))
}
func (d *Document) savePDF(path string, current bool) error {
	if len(d.Items) == 0 && len(d.dirt) == 0 && !isWorkbook(d.Path) {
		return errors.New(tr.placeImageFirst)
	}
	if sameFile(path, d.Path) {
		return errors.New(tr.protectOriginal)
	}
	if d.signed {
		return errors.New(tr.signedDocument)
	}
	data, err := d.pdfBytes(current)
	if err != nil {
		return err
	}
	if err := writeSafe(path, data); err != nil {
		return err
	}
	if !current || d.PDF.NumPages() == 1 {
		d.saved = slices.Clone(d.Items)
		d.savedDirt = maps.Clone(d.dirt)
	}
	return nil
}

func (d *Document) pdfBytes(current bool) ([]byte, error) {
	editor := d.PDF.Edit()
	if current {
		editor = cera.NewEditor()
		if err := editor.ImportPages(0, d.PDF, cera.EditPage{Index: d.Page, Fields: true}); err != nil {
			return nil, err
		}
	}
	imgs := make(map[inkKey]*cera.CanvasImage)
	for _, o := range d.Items {
		page := o.Page
		if current {
			if page != d.Page {
				continue
			}
			page = 0
		}
		key := o.inkKey()
		if imgs[key] == nil {
			imgs[key] = cera.NewCanvasImage(key.render())
		}
		err := editor.Draw(page, true, func(c *cera.Canvas) {
			s, co := math.Sincos(o.Angle * rad)
			half := o.size().mul(.5)
			c.Save()
			c.Transform(cera.Matrix{co, s, -s, co, o.Pos.X, o.Pos.Y})
			c.SetOpacity(o.Opacity)
			c.DrawImage(imgs[key], cera.Rect{X0: -half.X, Y0: -half.Y, X1: half.X, Y1: half.Y})
			c.Restore()
		})
		if err != nil {
			return nil, err
		}
	}
	if err := d.drawPaperNoise(editor, current); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := editor.Save(&out); err != nil {
		return nil, err
	}
	check, err := cera.Open(out.Bytes())
	if err != nil || check.NumPages() != editor.NumPages() {
		return nil, errors.New(tr.verifyPDF)
	}
	return out.Bytes(), nil
}
func sameFile(a, b string) bool {
	x, e := os.Stat(a)
	y, f := os.Stat(b)
	return (e == nil && f == nil && os.SameFile(x, y)) || filepath.Clean(a) == filepath.Clean(b)
}
func writeSafe(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pdfstamp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
