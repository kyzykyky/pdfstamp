package main

import (
	"encoding/json"
	"fmt"
	"image"
)

// Crop is the automatic trim of the filtered preview, in source coordinates.
// Keep it fixed on the page so a different threshold cannot move the stamp.
type recipe struct {
	Options    settings
	Crop       image.Rectangle
	Alpha      bool
	Dirt, Blur int
}

type editSource struct {
	recipe
	src *image.NRGBA
}

func (l *Library) source(a Asset, fallback *image.NRGBA) (*editSource, error) {
	if a.Recipe == nil {
		if fallback == nil {
			var err error
			fallback, err = l.load(a.ID)
			if err != nil {
				return nil, err
			}
		}
		return &editSource{recipe{Options: neutral, Crop: fallback.Rect, Alpha: !fallback.Opaque()}, fallback}, nil
	}
	im, err := l.loadPNG(sources, a.ID)
	if err != nil {
		return nil, err
	}
	return &editSource{*a.Recipe, im}, nil
}

// A transparent stamp already carries ink coverage. Adjust that coverage
// directly instead of estimating the paper colour a second time.
func filtered(src *image.NRGBA, opt settings, alpha bool) *image.NRGBA {
	if !alpha || opt == neutral {
		return process(src, opt)
	}
	dst := resize(src, 2400)
	for i := 0; i < len(dst.Pix); i += 4 {
		p := dst.Pix[i : i+4]
		a := int(p[3])
		if a == 0 {
			continue
		}
		// Transparent files can still have patches of white paper.
		if opt.Clean > 0 {
			contrast := 255 - int(min(p[0], p[1], p[2]))
			a = a * min(24, max(0, contrast-opt.Clean)) / 24
		}
		switch opt.Tone {
		case 1:
			chroma := int(p[2]) - max(int(p[0]), int(p[1]))
			if chroma < 4 {
				a = 0
			}
			p[0], p[1], p[2] = 0, 71, 255
		case 2:
			a = a * (255 - int(max(p[0], p[1], p[2]))) / 255
			p[0], p[1], p[2] = 0, 0, 0
		}
		den := (255 - opt.Clean) * 100
		p[3] = byte(min(255, (max(0, a-opt.Clean)*255*opt.Strength+den/2)/den))
	}
	if opt.Noise > 0 {
		despeckle(dst, opt.Noise)
	}
	return dst
}

func (o settings) levels() [3]float32 {
	return [3]float32{float32(o.Clean) / 80, float32(o.Noise) / 16, float32(o.Strength-50) / 150}
}
func (o *settings) setLevels(clean, noise, strength float32) {
	o.Clean = int(clean*80 + .5)
	o.Noise = int(noise*16 + .5)
	o.Strength = 50 + int(strength*150+.5)
}

// Older libraries could store non-neutral values with processing switched off.
func (o *settings) UnmarshalJSON(data []byte) error {
	type saved settings
	var v struct {
		saved
		Raw bool
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*o = settings(v.saved)
	if v.Raw {
		*o = neutral
	}
	return nil
}

// With removal at zero, keep the paper opaque even when changing ink strength.
func keepPaper(src *image.NRGBA, o settings) *image.NRGBA {
	dst := resize(src, max(src.Rect.Dx(), src.Rect.Dy()))
	if o == neutral {
		return dst
	}
	for i := 0; i < len(dst.Pix); i += 4 {
		p := dst.Pix[i : i+4]
		if p[3] == 0 {
			continue
		}
		if o.Tone == 1 {
			blue := max(0, int(p[2])-int(max(p[0], p[1])))
			p[0], p[1], p[2] = byte(255-blue), byte(255-blue*72/100), 255
		} else if o.Tone == 2 {
			v := max(p[0], p[1], p[2])
			p[0], p[1], p[2] = v, v, v
		}
		for c := range 3 {
			p[c] = byte(max(0, 255-((255-int(p[c]))*o.Strength+50)/100))
		}
	}
	if o.Noise > 0 {
		mask := image.NewNRGBA(dst.Rect)
		for i := 0; i < len(dst.Pix); i += 4 {
			p := dst.Pix[i : i+4]
			if p[3] > 0 && min(p[0], p[1], p[2]) < 235 {
				mask.Pix[i+3] = 255
			}
		}
		despeckle(mask, o.Noise)
		for i := 0; i < len(dst.Pix); i += 4 {
			p := dst.Pix[i : i+4]
			if p[3] > 0 && min(p[0], p[1], p[2]) < 235 && mask.Pix[i+3] == 0 {
				p[0], p[1], p[2] = 255, 255, 255
			}
		}
	}
	return dst
}

type filterPanel [5]*sliderState

func (f filterPanel) sync(o settings, dirt, blur int) {
	levels := o.levels()
	for i, v := range levels {
		f[i].Value = v
	}
	f[3].Value = float32(dirt) / 100
	f[4].Value = float32(blur) / 100
}
func (f filterPanel) values(tone int) (settings, int, int) {
	o := settings{Tone: tone}
	o.setLevels(f[0].Value, f[1].Value, f[2].Value)
	return o, int(f[3].Value*100 + .5), int(f[4].Value*100 + .5)
}
func (f filterPanel) dragging() bool {
	for _, v := range f {
		if v.Dragging() {
			return true
		}
	}
	return false
}
func (f filterPanel) layout(s surface, x, y, w, step float64, tone *int, id string) bool {
	changed := false
	for i, label := range []string{tr.backgroundRemoval, tr.removeSpecks, tr.saturation, tr.dirt, tr.blur} {
		v := f[i]
		if i == 0 {
			s.tourTarget("clean", x, y, w, 46)
		}
		if i == 2 {
			s.tourTarget("contrast", x, y, w, 46)
		}
		s.label(x, y, w-48, 22, 13, label, muted, true)
		old := v.Value
		s.slider(x, y+20, w, v)
		changed = changed || v.Value != old
		val := []int{0, 0, 50, 0, 0}[i] + int(v.Value*[]float32{80, 16, 150, 100, 100}[i]+.5)
		text := fmt.Sprint(val)
		if i >= 2 {
			text += "%"
		}
		s.mid(x+w-48, y, 48, 22, 13, text, blue, true)
		y += step
	}
	if s.button(id+"Color", x, y, w, 32, []string{tr.allInk, tr.blueInk, tr.blackInk}[*tone], nil, light) {
		*tone = (*tone + 1) % 3
		changed = true
	}
	if s.button(id+"Reset", x, y+40, w, 32, tr.resetFilters, iReset, light) {
		f.sync(neutral, 0, 0)
		*tone = 0
		changed = true
	}
	if changed {
		s.ui.wake()
	}
	return changed
}
