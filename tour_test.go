package main

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
)

func TestTourFlow(t *testing.T) {
	b := newBench(t, 1)
	dir := t.TempDir()
	b.offerTour(dir)
	if b.tour == nil || b.tour.step != invitation {
		t.Fatal("missing first-launch invitation")
	}
	b.frame()
	shoot := func(id string) {
		if b.gpu != nil {
			check(t, os.MkdirAll("tmp/ui", 0755))
			b.capture("tour-" + id)
		}
	}
	shoot("intro")
	b.click(468, 516) // skip
	if b.tour != nil {
		t.Fatal("skip")
	}
	b.offerTour(dir)
	if b.tour != nil {
		t.Fatal("skipped invitation was shown twice")
	}

	// The user's unsaved changes, library and search must survive both exits.
	b.demo()
	original := b.doc
	original.Path = filepath.Join(t.TempDir(), tr.demoFilename)
	original.Items[0].Angle += 5
	before := original.copyState()
	b.search.SetText("abc")
	userAsset, err := b.lib.save(Asset{Name: "signature", Width: 29}, fixture(t, "signature"))
	check(t, err)
	check(t, b.reload())
	b.frame()
	untouched := func() {
		t.Helper()
		if b.tour != nil || b.doc != original || !b.doc.dirty() || !slices.Equal(b.doc.Items, before.Items) ||
			b.search.Text() != "abc" || b.edit != nil || b.importing != nil {
			t.Fatal("user workspace was changed")
		}
		items, err := b.lib.list()
		check(t, err)
		if len(items) != 1 || items[0].ID != userAsset.ID || items[0].Count != userAsset.Count {
			t.Fatal("tutorial modified the real library")
		}
	}
	b.click(883, 32)
	b.click(762, 514)
	if b.tour == nil || b.tour.step != showOpen {
		t.Fatal("toolbar/start")
	}
	// Real input must not reach the simulated workspace.
	b.click(113, 145)
	b.router.Queue(key.Event{Name: "O", Modifiers: key.ModShortcut, State: key.Press})
	b.frame()
	if b.tour.scene.after != nil || b.tour.scene.edit != nil {
		t.Fatal("click or shortcut leaked through overlay")
	}
	b.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	b.frame()
	untouched()

	b.frame()
	b.click(883, 32)
	b.click(762, 514)
	for step := showOpen; step <= showSave; step++ {
		tour := b.tour
		if tour == nil || tour.step != step {
			t.Fatalf("step %d", step)
		}
		tour.started = time.Now().Add(-3 * time.Second)
		b.frame()
		v := tour.scene
		r := v.spot
		if r.w <= 0 || r.h <= 0 || r.x < 0 || r.y < 0 || r.x+r.w > 1240 || r.y+r.h > 800 {
			t.Fatalf("missing target %d: %+v", step, r)
		}
		shoot(fmt.Sprintf("%02d", step))
		switch step {
		case showOpen:
			if v.doc.PDF.NumPages() != 1 || len(v.doc.Items) != 0 {
				t.Fatal("empty example")
			}
		case showContrast:
			if v.edit.opts.Strength != signatureContrast {
				t.Fatal("contrast")
			}
		case showName:
			if v.edit.name.Text() != tr.tourSignature {
				t.Fatal("rename")
			}
		case showMove:
			if v.doc.current().Pos != signatureTarget || len(v.assets) != 1 {
				t.Fatal("move")
			}
		case showResize:
			if v.doc.current().W != 50*pt {
				t.Fatal("resize")
			}
		case showRotate:
			if v.doc.current().Angle != -14 || len(v.assets) != 2 {
				t.Fatal("stamp")
			}
		case showSave:
			if len(tour.output) == 0 || v.doc.current() != nil {
				t.Fatal("no output")
			}
			path := filepath.Join(t.TempDir(), tr.tourOutput)
			if err := b.writeExample(original.Path); err == nil || tour.saved {
				t.Fatal("tutorial overwrote the open document")
			}
			check(t, b.writeExample(path))
			if !tour.saved {
				t.Fatal("save not confirmed")
			}
			if b.gpu != nil {
				check(t, writeSafe(filepath.Join("tmp/ui", tr.tourOutput), tour.output))
			}
			exported, err := loadPDF(path)
			check(t, err)
			a, err := v.doc.render(0, 1)
			check(t, err)
			z, err := exported.render(0, 1)
			check(t, err)
			for _, at := range []point{signatureTarget, stampTarget} {
				box := image.Rect(int(at.X)-65, int(at.Y)-50, int(at.X)+65, int(at.Y)+50)
				changed := 0
				for y := box.Min.Y; y < box.Max.Y; y++ {
					start, end := a.PixOffset(box.Min.X, y), a.PixOffset(box.Max.X, y)
					if !bytes.Equal(a.Pix[start:end], z.Pix[start:end]) {
						changed++
					}
				}
				if changed < 12 {
					t.Fatalf("missing exported image near %v", at)
				}
			}
		}
		if step == showMove || step == showSave {
			b.click(495, 758)
			if b.tour.step != step-1 {
				t.Fatal("back")
			}
			b.click(625, 758)
			if b.tour.step != step {
				t.Fatal("forward after back")
			}
		}
		if step == showContrast {
			pos := tour.cardPosition(surface{w: 1240, h: 800})
			b.click(pos.X+240, pos.Y+183)
		} else {
			b.click(625, 758)
		}
	}
	untouched()
}

func TestTourEarlyExit(t *testing.T) {
	b := newBench(t, 1)
	dir := t.TempDir()
	b.offerTour(dir)
	b.frame()
	press := func(k key.Name) {
		b.router.Queue(key.Event{Name: k, State: key.Press})
		b.frame()
		b.frame()
	}
	press(key.NameReturn)
	press(key.NameRightArrow)
	press(key.NameLeftArrow)
	if b.tour == nil || b.tour.step != showOpen {
		t.Fatal("keyboard navigation")
	}
	for range 4 {
		b.click(625, 758)
	}
	if b.tour == nil || b.tour.scene.edit == nil {
		t.Fatal("editor missing")
	}
	b.click(743, 758)
	b.offerTour(dir)
	if b.tour != nil || b.doc != nil || b.edit != nil || len(b.assets) != 0 {
		t.Fatal("early exit did not clear tutorial")
	}
}

func TestTourLayout(t *testing.T) {
	b := newBench(t, 1)
	b.tour = &tutorial{}
	guide := b.tour
	start := time.Now()
	for _, size := range []struct{ w, h, dp float64 }{
		{970, 620, 1}, {970, 620, 1.25}, {1240, 800, 1.5}, {1920, 1080, 2}, {2560, 1440, 1},
	} {
		w, h, dp := size.w, size.h, size.dp
		back, bottom := w/2-195, h-72
		nav := image.Rect(int(back), int(bottom), int(back+390), int(bottom+58))
		for i := showOpen; i <= showSave; i++ {
			check(t, guide.enter(i, start))
			for _, dt := range []time.Duration{0, 800 * time.Millisecond, 3 * time.Second} {
				b.ops.Reset()
				g := layout.Context{Ops: &b.ops, Source: b.router.Source(), Now: start.Add(dt), Metric: unit.Metric{PxPerDp: float32(dp), PxPerSp: float32(dp)}, Constraints: layout.Exact(image.Pt(int(w*dp), int(h*dp)))}
				s := surface{ctx: g, ui: b.UI, w: w, h: h, dp: dp, offset: image.Pt(13, 27)}
				b.UI.frame(s)
				b.router.Frame(&b.ops)
				r := guide.scene.spot
				spot := image.Rect(int(r.x-6), int(r.y-6), int(r.x+r.w+6), int(r.y+r.h+6))
				pos := guide.cardPosition(s)
				card := image.Rect(int(pos.X), int(pos.Y), int(pos.X+tourCardWidth), int(pos.Y+tourCardHeight))
				window := image.Rect(0, 0, int(w), int(h))
				if r.w == 0 || !spot.In(window) || !card.In(window) || card.Overlaps(spot) || nav.Overlaps(spot) || card.Overlaps(nav) {
					t.Fatalf("step %d, %v at %v: target %v, card %v, navigation %v", i, size, dt, spot, card, nav)
				}
			}
		}
	}
}
