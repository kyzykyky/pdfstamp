package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type benchUI struct {
	t *testing.T
	*UI
	router input.Router
	ops    op.Ops
	gpu    *headless.Window
	dp     float64
	size   image.Point
}

func newBench(t *testing.T, dp float64) *benchUI {
	l, err := openLibrary(t.TempDir())
	check(t, err)
	t.Cleanup(func() { l.db.Close() })
	u := &UI{theme: material.NewTheme(), lib: l, buttons: map[string]*widget.Clickable{}}
	u.theme.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	u.theme.ContrastBg = blue
	u.theme.Fg = ink
	u.list.Axis = layout.Vertical
	check(t, u.reload())
	b := &benchUI{t: t, UI: u, dp: dp, size: image.Pt(int(dp*1240), int(dp*800))}
	if os.Getenv("PDFSTAMP_SCREENSHOTS") == "1" {
		w, e := headless.NewWindow(b.size.X, b.size.Y)
		check(t, e)
		b.gpu = w
		t.Cleanup(w.Release)
		check(t, os.MkdirAll("tmp/ui", 0755))
	}
	return b
}
func (b *benchUI) frame() { b.draw(b.UI.frame) }
func (b *benchUI) draw(render func(surface)) {
	b.ops.Reset()
	g := layout.Context{Ops: &b.ops, Source: b.router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: float32(b.dp), PxPerSp: float32(b.dp)}, Constraints: layout.Exact(b.size)}
	render(surface{ctx: g, ui: b.UI, dp: b.dp, w: 1240, h: 800})
	b.router.Frame(&b.ops)
	if b.gpu != nil {
		check(b.t, b.gpu.Frame(&b.ops))
	}
	if b.after != nil {
		cb := b.after
		b.after = nil
		cb()
	}
}
func (b *benchUI) capture(name string) *image.RGBA {
	out := image.NewRGBA(image.Rectangle{Max: b.size})
	check(b.t, b.gpu.Screenshot(out))
	if name != "" {
		p, e := encodePNG(out)
		check(b.t, e)
		check(b.t, writeSafe(fmt.Sprintf("tmp/ui/%s-%g.png", name, b.dp), p))
	}
	return out
}
func (b *benchUI) queue(k pointer.Kind, c point, id pointer.ID) {
	ev := pointer.Event{Source: pointer.Mouse, PointerID: id, Kind: k, Position: f32.Pt(float32(c.X*b.dp), float32(c.Y*b.dp))}
	if k != pointer.Release {
		ev.Buttons = pointer.ButtonPrimary
	}
	b.router.Queue(ev)
}
func (b *benchUI) screen(p point) point {
	v := b.view
	return point{math.Round(258*b.dp) / b.dp, (math.Round(64*b.dp) + math.Round(52*b.dp)) / b.dp}.add(v.origin).add(p.mul(v.scale))
}
func (b *benchUI) checkPosition(want point) {
	b.t.Helper()
	p := b.doc.current()
	if p == nil {
		b.t.Fatal("lost selection")
	}
	if dist := b.screen(p.Pos).sub(want).len(); dist > 0.25 {
		b.t.Errorf("object %v, expected %v (offset %.1f dp, mode %s)", b.screen(p.Pos), want, dist, b.view.mode)
	}
	if b.gpu == nil {
		return
	}
	img := b.capture("")
	// Look for the unique magenta test stamp, independent of hit testing and viewport code.
	x0, y0, x1, y1 := img.Rect.Dx(), img.Rect.Dy(), 0, 0
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 220 && c.G < 40 && c.B > 202 {
				x0 = min(x0, x)
				x1 = max(x1, x)
				y0 = min(y0, y)
				y1 = max(y1, y)
			}
		}
	}
	seen := point{float64(x0+x1+1) * .5 / b.dp, float64(y0+y1+1) * .5 / b.dp}
	if x1 == 0 || seen.sub(want).len() > 1.5 {
		b.t.Errorf("drawn %v, expected %v, mode %s", seen, want, b.view.mode)
	}
}

func TestDragFrames(t *testing.T) {
	for _, dp := range []float64{1, 1.25, 1.5} {
		t.Run(fmt.Sprintf("%g", dp), func(t *testing.T) {
			b := newBench(t, dp)
			d, e := loadPDF("examples/invoice.pdf")
			check(t, e)
			b.setDoc(d)
			im := image.NewNRGBA(image.Rect(0, 0, 320, 190))
			for y := range 190 {
				for x := range 320 {
					im.SetNRGBA(x, y, color.NRGBA{R: 255, B: 245, A: 255})
				}
			}
			d.place(Placement{Img: im, Pos: point{299, 418}, W: 116, Angle: -15, Opacity: 1})
			b.view.zoom = 1.65
			b.frame()
			b.view.pan = point{20, -42}
			b.frame()
			orig := b.screen(d.current().Pos)
			grip := point{18, -8}
			b.queue(pointer.Move, orig.add(grip), 1)
			b.frame()
			b.queue(pointer.Press, orig.add(grip), 1)
			b.frame()
			b.checkPosition(orig)
			var to point
			for i := 1; i <= 8; i++ {
				to = orig.add(point{float64(i * 15), float64(i * 10)})
				b.queue(pointer.Move, to.add(grip).sub(point{4, 2}), 1)
				b.queue(pointer.Move, to.add(grip), 1)
				b.frame()
				b.checkPosition(to)
				if i == 4 && b.gpu != nil {
					b.capture("move")
				}
			}
			b.queue(pointer.Release, to.add(grip), 1)
			b.frame()
			b.checkPosition(to)
			d.undo(false)
			b.frame()
			b.checkPosition(orig)

			// Simulate displaced captured motion while the real client cursor is accurate.
			cursor := orig.add(grip)
			b.mousePosition = func() (image.Point, bool) {
				return image.Pt(int(math.Round(cursor.X*dp)), int(math.Round(cursor.Y*dp))), true
			}
			b.queue(pointer.Press, cursor, 1)
			b.frame()
			for i := 1; i <= 7; i++ {
				cursor = orig.add(grip).add(point{float64(11 * i), float64(-12 * i)})
				b.queue(pointer.Move, cursor.sub(point{258, 116}), 1)
				b.frame()
				b.checkPosition(point{math.Round(cursor.X*dp) / dp, math.Round(cursor.Y*dp) / dp}.sub(grip))
			}
			b.queue(pointer.Release, cursor, 1)
			b.frame()
			b.checkPosition(cursor.sub(grip))

			// Drag from the library onto a zoomed page; the preview must agree with the drop.
			_, e = b.lib.save(Asset{Name: "Тест", Width: 35}, im)
			check(t, e)
			check(t, b.reload())
			b.frame()
			b.queue(pointer.Press, point{59, 338}, 2)
			b.frame()
			cursor = b.screen(point{215, 430})
			b.queue(pointer.Move, cursor.sub(point{200, 90}), 2)
			b.frame()
			if b.dragAsset == nil || b.dragPoint.sub(cursor).len() > .75 {
				t.Fatal("dragging from library", b.dragPoint, cursor)
			}
			b.queue(pointer.Release, cursor, 2)
			b.frame()
			b.frame()
			if len(d.Items) != 2 || b.screen(d.current().Pos).sub(cursor).len() > .5 {
				t.Fatal("drop mismatch", b.screen(d.current().Pos), cursor)
			}
		})
	}
}

func TestSearchPosition(t *testing.T) {
	if os.Getenv("PDFSTAMP_SCREENSHOTS") != "1" {
		t.Skip("requires GPU")
	}
	for _, dp := range []float64{1, 1.25, 1.5} {
		b := newBench(t, dp)
		for _, value := range []string{"", "Поиск по названию"} {
			b.search.SetText(value)
			b.frame()
			name := "hint"
			if value != "" {
				name = "query"
			}
			im := b.capture(name)
			top, bottom := im.Rect.Dy(), 0
			for y := int(216 * dp); y < int(249*dp); y++ {
				for x := int(51 * dp); x < int(217*dp); x++ {
					if im.RGBAAt(x, y).R < 172 {
						top = min(top, y)
						bottom = max(bottom, y)
					}
				}
			}
			center := float64(top+bottom+1) * .5 / dp
			t.Log(dp, name, center, "expected 232.5")
			if math.Abs(center-232.5) > 1.75 {
				t.Errorf("%s is not vertically centered at scale %.2f", name, dp)
			}
		}
	}
}
