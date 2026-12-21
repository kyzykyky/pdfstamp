package main

import (
	"image"
	"sync"

	"gioui.org/op/paint"
	"github.com/timzifer/cera"
)

// A transparent texture keeps the underlying text and vector content intact.
// Reuse the same texture at different opacities on screen and in the PDF.
var paperTexture = sync.OnceValue(func() *image.NRGBA {
	const w, h = 1024, 1448
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		band := grain(5, y/3) / 64
		for x := 0; x < w; x++ {
			i := y*dst.Stride + x*4
			n := grain(x, y)
			a := n/14 + band
			if grain(x, 17) > 252 {
				a += 7
			}
			if n < 3 {
				a += 60
			}
			if grain(x/2, y/2) < 1 {
				a += 95
			}
			// Occasional light points also break up areas of solid ink.
			if n > 246 {
				dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2] = 255, 255, 255
				a = 40 + (n-246)*8
			}
			dst.Pix[i+3] = uint8(a)
		}
	}
	return dst
})

func (p *pageProperties) drawNoise(s surface, origin, size point, amount int) {
	if p.noise.Size().X == 0 {
		p.noise = paint.NewImageOp(paperTexture())
	}
	defer paint.PushOpacity(s.Ops, float32(amount)/100).Pop()
	s.image(p.noise, origin.X, origin.Y, size.X, size.Y)
}

func (d *Document) drawPaperNoise(editor *cera.Editor, current bool) error {
	if len(d.dirt) == 0 {
		return nil
	}
	var texture *cera.CanvasImage
	for page := 0; page < d.PDF.NumPages(); page++ {
		amount := d.dirt[page]
		if amount == 0 || (current && page != d.Page) {
			continue
		}
		size, err := d.size(page)
		if err != nil {
			return err
		}
		target := page
		if current {
			target = 0
		}
		if texture == nil {
			texture = cera.NewCanvasImage(paperTexture())
		}
		err = editor.Draw(target, true, func(c *cera.Canvas) {
			c.Save()
			c.SetOpacity(float64(amount) / 100)
			c.DrawImage(texture, cera.Rect{X1: size.X, Y1: size.Y})
			c.Restore()
		})
		if err != nil {
			return err
		}
	}
	return nil
}
