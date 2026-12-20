package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"

	"gioui.org/op/paint"
)

type tourStep int

const (
	invitation tourStep = iota
	showOpen
	showAdd
	showClean
	showContrast
	showName
	showInsert
	showMove
	showResize
	showAddStamp
	showStampEditor
	showRotate
	showSave
)

var lessons = [...]struct{ target, title, description string }{
	showOpen:        {"open", tr.tourLoadTitle, tr.tourLoadBody},
	showAdd:         {"addAsset", tr.tourAddTitle, tr.tourAddBody},
	showClean:       {"clean", tr.tourCleanTitle, tr.tourCleanBody},
	showContrast:    {"contrast", tr.tourContrastTitle, tr.tourContrastBody},
	showName:        {"imageName", tr.tourNameTitle, tr.tourNameBody},
	showInsert:      {"paste", tr.tourInsertTitle, tr.tourInsertBody},
	showMove:        {"placement", tr.tourMoveTitle, tr.tourMoveBody},
	showResize:      {"placement", tr.tourSizeTitle, tr.tourSizeBody},
	showAddStamp:    {"addAsset", tr.tourStampTitle, tr.tourStampBody},
	showStampEditor: {"paste", tr.tourStampEditTitle, tr.tourStampEditBody},
	showRotate:      {"placement", tr.tourRotateTitle, tr.tourRotateBody},
	showSave:        {"save", tr.tourSaveTitle, tr.tourSaveBody},
}

// The scene has its own document, editors, widgets and in-memory library.
// It never receives input and has no handle to the user's database.
type tutorial struct {
	marker           string
	step             tourStep
	started          time.Time
	scene            *UI
	signature, stamp tourImage
	output           []byte
	saved            bool
}

func (u *UI) offerTour(configDir string) {
	marker := filepath.Join(configDir, "tutorial-seen")
	if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
		u.tour = &tutorial{marker: marker}
	}
}

// This preference belongs to the local user, not to a portable library.
func (t *tutorial) acknowledge() error {
	if t.marker == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(t.marker), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(t.marker, []byte("1\n"), 0600); err != nil {
		return err
	}
	t.marker = ""
	return nil
}

const (
	initialContrast   = 68
	signatureContrast = 154
)

func (t *tutorial) prepare() error {
	d, err := tutorialInvoice()
	if err != nil {
		return err
	}
	t.signature, err = loadTourImage("signature", tr.tourSignature, 32, signatureContrast)
	if err != nil {
		return err
	}
	t.stamp, err = loadTourImage("stamp", tr.demoStamp, 42, normal.Strength)
	if err != nil {
		return err
	}
	v := newUI()
	v.setDoc(d)
	v.view.size, err = d.size(0)
	if err != nil {
		return err
	}
	v.rows = map[string]*row{}
	for _, im := range []tourImage{t.signature, t.stamp} {
		v.rows[im.asset.ID] = &row{thumb: paint.NewImageOp(im.ink)}
	}
	t.scene = v
	return nil
}

// Reconstruct each step from immutable samples. Back and fast clicks do not
// depend on how many animation frames ran during any previous step.
func (t *tutorial) enter(step tourStep, now time.Time) error {
	if t.scene == nil {
		if err := t.prepare(); err != nil {
			return err
		}
	}
	t.step, t.started = step, now
	v := t.scene
	v.spot = &tourSpot{id: lessons[step].target, step: step}
	v.view.zoom = 1
	if step == showMove || step == showResize || step == showRotate {
		v.view.zoom = 1.45
	}
	v.edit, v.assets = nil, nil
	d := v.doc
	d.snapshot = snapshot{Selected: -1}
	if step >= showClean && step <= showInsert {
		p := newPhoto(Asset{Name: tr.tourSignature, Width: t.signature.asset.Width}, t.signature.source)
		if step < showName {
			p.name.SetText("signature")
		}
		p.strength.Value = (initialContrast - 50) / 150.0
		if step > showContrast {
			p.strength.Value = (signatureContrast - 50) / 150.0
		}
		v.edit = p
	}
	if step >= showMove {
		v.assets = []Asset{t.signature.asset}
		sig := t.signature.place(signatureTarget)
		if step > showResize {
			sig.W = 50 * pt
		}
		d.Items = []Placement{sig}
		if step <= showResize {
			d.Selected = 0
		}
	}
	if step == showStampEditor {
		v.edit = newPhoto(Asset{Name: t.stamp.asset.Name, Width: t.stamp.asset.Width}, t.stamp.source)
	}
	if step >= showRotate {
		v.assets = []Asset{t.stamp.asset, t.signature.asset}
		seal := t.stamp.place(stampTarget)
		seal.Angle = -14
		d.Items = append(d.Items, seal)
		if step == showRotate {
			d.Selected = 1
		}
	}
	if step == showSave && len(t.output) == 0 {
		data, err := d.pdfBytes(false)
		if err != nil {
			return err
		}
		t.output = data
	}
	t.animate(now)
	return nil
}

func (t *tutorial) animate(now time.Time) bool {
	v := t.scene
	seconds := now.Sub(t.started).Seconds()
	duration := 1.4
	if t.step == showRotate {
		duration = 2.1
	}
	ease := func(x float64) float64 {
		x = clamp(x, 0, 1)
		return x * x * (3 - 2*x)
	}
	progress := (seconds - .18) / duration
	k := ease(progress)
	center := v.view.size.mul(.5)
	switch t.step {
	case showClean:
		v.edit.showOrig = seconds < .55
		return v.edit.showOrig
	case showContrast:
		// Quantize the filter, which reprocesses the pixels on each change.
		value := initialContrast + math.Round(k*(signatureContrast-initialContrast))
		v.edit.strength.Value = float32((value - 50) / 150)
	case showName:
		runes := []rune(tr.tourSignature)
		name := string(runes[:int(math.Round(k*float64(len(runes))))])
		if progress <= 0 {
			name = "signature"
		}
		if v.edit.name.Text() != name {
			v.edit.name.SetText(name)
		}
	case showMove:
		v.doc.Items[0].Pos = center.add(signatureTarget.sub(center).mul(k))
	case showResize:
		v.doc.Items[0].W = (t.signature.asset.Width + (50-t.signature.asset.Width)*k) * pt
	case showRotate:
		p := &v.doc.Items[1]
		p.Pos = center.add(stampTarget.sub(center).mul(ease(progress / .56)))
		p.Angle = -14 * ease((progress-.56)/.44)
	default:
		return false
	}
	return progress < 1
}

func (u *UI) tourAction(next tourStep) {
	t := u.tour
	if err := t.acknowledge(); err != nil {
		u.notice(err.Error())
	}
	if next <= invitation || next > showSave {
		u.tour = nil
	} else if err := t.enter(next, time.Now()); err != nil {
		u.tour = nil
		u.fail(err)
	}
	u.wake()
}

func (u *UI) saveExample() {
	path, err := chooseSave(tr.tourOutput, "pdf")
	if u.fail(err) {
		return
	}
	if !u.fail(u.writeExample(path)) {
		u.wake()
	}
}

func (u *UI) writeExample(path string) error {
	if u.doc != nil && sameFile(path, u.doc.Path) {
		return errors.New(tr.protectOriginal)
	}
	if err := writeSafe(path, u.tour.output); err != nil {
		return err
	}
	u.tour.saved = true
	return nil
}
