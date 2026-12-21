package main

import (
	"image"
	"math"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// Reproduce a captured Windows mouse returning a stale drag position while
// the native cursor is still over the track. Press and release are accurate.
func TestSliderCapturedMouse(t *testing.T) {
	for _, editor := range []bool{false, true} {
		name := "properties"
		if editor {
			name = "photo"
		}
		t.Run(name, func(t *testing.T) {
			b := newBench(t, 1.25)
			b.demo()
			x, w, y, step, n := 1024., 202., 581., 47., 2
			if editor {
				im, err := readImage("examples/stamp.jpg")
				check(t, err)
				b.edit = newPhoto(Asset{Name: "stamp", Width: 40}, resize(im, 400))
				x, w, y, step, n = 926, 274, 288, 50, 5
			}
			frame := func() { b.draw(b.windowFrame) }
			frame()
			for i := 0; i < n; i++ {
				get := func() float64 {
					if editor {
						p := b.edit
						return float64(p.panel()[i].Value)
					}
					v := b.doc.current()
					return float64([]int{v.Dirt, v.Blur}[i]) / 100
				}
				start := get()
				before := len(b.doc.past)
				if editor {
					before = len(b.edit.history.past)
				}
				at := func(v float64) point { return point{x + 7 + v*(w-14), y + float64(i)*step + captionHeight} }
				b.queue(pointer.Press, at(start), 1)
				frame()
				for _, val := range []float64{.28, .82, .48} {
					pos := at(val)
					b.mousePosition = func() (image.Point, bool) {
						return image.Pt(int(math.Round(pos.X*b.dp)), int(math.Round(pos.Y*b.dp))), true
					}
					b.queue(pointer.Move, point{70, pos.Y - 120}, 1)
					frame()
					if math.Abs(get()-val) > .02 {
						t.Fatalf("slider %d drag: got %.3f want %.3f", i, get(), val)
					}
				}
				b.queue(pointer.Release, at(.66), 1)
				frame()
				b.mousePosition = nil
				frame()
				if math.Abs(get()-.66) > .02 {
					t.Fatalf("slider %d release: %.3f", i, get())
				}
				after := len(b.doc.past)
				if editor {
					after = len(b.edit.history.past)
				}
				if after != before+1 {
					t.Fatalf("steps: %d", after-before)
				}
				b.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press})
				frame()
				b.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Release})
				frame()
				if math.Abs(get()-start) > .01 {
					t.Fatal("undo slider", i, get(), start)
				}
			}
		})
	}
}
