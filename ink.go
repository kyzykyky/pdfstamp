package main

import (
	"image"
	"math"
)

// Comparable settings keep the original image shared by copies and undo states.
type inkKey struct {
	src        *image.NRGBA
	dirt, blur int
	source     *editSource
	filters    settings
}

func (p Placement) inkKey() inkKey {
	k := inkKey{src: p.Img, dirt: p.Dirt, blur: p.Blur}
	if p.source != nil && p.filters == p.source.Options && p.Dirt == p.source.Dirt && p.Blur == p.source.Blur {
		return inkKey{src: p.Img}
	}
	if p.source != nil && (p.filters != p.source.Options || p.source.Dirt != 0 || p.source.Blur != 0) {
		k.source, k.filters = p.source, p.filters
	}
	return k
}

// A fixed texture in image coordinates keeps the marks stationary when the
// object moves, rotates or changes scale, including during PDF export.
func grain(x, y int) int {
	n := uint32(x)*0x9e3779b1 + uint32(y)*0x85ebca77 + 0x1329
	n = (n ^ (n >> 16)) * 0x7feb352d
	n = (n ^ (n >> 15)) * 0x846ca68b
	return int(n >> 24)
}

func (k inkKey) render() *image.NRGBA {
	if k.source != nil {
		im := filtered(k.source.src, k.filters, k.source.Alpha)
		k.src = resize(im.SubImage(k.source.Crop), 2400)
	}
	if k.dirt == 0 && k.blur == 0 {
		return k.src
	}
	w, h := k.src.Rect.Dx(), k.src.Rect.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	cell := max(2, max(w, h)/260)
	for y := 0; y < h; y++ {
		row := k.src.Pix[y*k.src.Stride:][:4*w]
		out := dst.Pix[y*dst.Stride:][:4*w]
		copy(out, row)
		if k.dirt == 0 {
			continue
		}
		for x := 0; x < w; x++ {
			i := 4 * x
			a := int(row[i+3])
			if a == 0 {
				// Sparse flecks next to a stroke, always sampled from the original ink.
				n := grain(x, y)
				if n < k.dirt/3 {
					dx := grain(x+137, y)%(cell*4+1) - cell*2
					dy := grain(x, y+179)%(cell*4+1) - cell*2
					if x+dx >= 0 && x+dx < w && y+dy >= 0 && y+dy < h {
						j := (y+dy)*k.src.Stride + (x+dx)*4
						if op := k.src.Pix[j+3]; op > 0 {
							copy(out[i:i+3], k.src.Pix[j:j+3])
							out[i+3] = byte(int(op) * k.dirt / 140)
						}
					}
				}
				continue
			}
			// Fine dry spots plus larger patches of uneven ink coverage.
			noise := grain(x, y)
			patch := grain(x/cell, y/cell)
			loss := max(0, patch-80)/2 + noise/6
			if noise+patch/3 < k.dirt*3/4 || patch < k.dirt/4 {
				loss = 245
			}
			out[i+3] = byte(a * (25500 - loss*k.dirt) / 25500)
		}
	}
	if k.blur == 0 {
		return dst
	}
	// Filter premultiplied channels so transparent white pixels cannot create
	// a pale outline. Fractional edge weights give a continuous slider.
	radius := float64(k.blur) / 100 * max(1.4, float64(max(w, h))/205)
	r := int(radius)
	frac := int(math.Round((radius - float64(r)) * 256))
	div := (2*r+1)*256 + 2*frac
	tmp := make([]byte, len(dst.Pix))
	for i := 0; i < len(dst.Pix); i += 4 {
		a := int(dst.Pix[i+3])
		for c := 0; c < 3; c++ {
			dst.Pix[i+c] = byte((int(dst.Pix[i+c])*a + 127) / 255)
		}
	}
	pass := func(in, out []byte, lines, length, step, stride int) {
		for l := 0; l < lines; l++ {
			base := l * stride
			for c := 0; c < 4; c++ {
				sum := 0
				for j := 0; j <= min(r, length-1); j++ {
					sum += int(in[base+j*step+c])
				}
				for j := 0; j < length; j++ {
					i := base + j*step + c
					v := sum * 256
					if j > r {
						v += frac * int(in[i-(r+1)*step])
					}
					if j+r+1 < length {
						right := int(in[i+(r+1)*step])
						v += frac * right
						sum += right
					}
					if j >= r {
						sum -= int(in[i-r*step])
					}
					out[i] = byte((v + div/2) / div)
				}
			}
		}
	}
	pass(dst.Pix, tmp, h, w, 4, w*4)
	pass(tmp, dst.Pix, w, h, w*4, 4)
	for i := 0; i < len(dst.Pix); i += 4 {
		a := int(dst.Pix[i+3])
		if a == 0 {
			continue
		}
		for c := 0; c < 3; c++ {
			dst.Pix[i+c] = byte(min(255, (int(dst.Pix[i+c])*255+a/2)/a))
		}
	}
	return dst
}
