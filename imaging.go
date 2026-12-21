package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
)

// Photos are reduced only once, before any adjustment. Never resize a rotated preview.
func resize(src image.Image, limit int) *image.NRGBA {
	b := src.Bounds()
	k := math.Min(1, float64(limit)/float64(max(b.Dx(), b.Dy())))
	dst := image.NewNRGBA(image.Rect(0, 0, max(1, int(math.Round(k*float64(b.Dx())))), max(1, int(math.Round(k*float64(b.Dy()))))))
	if k == 1 {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	} else {
		xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	}
	return dst
}

func readImage(path string) (*image.NRGBA, error) {
	b, err := readLimit(path, 64<<20)
	if err != nil {
		return nil, err
	}
	return decodeImage(b)
}
func decodeImage(b []byte) (*image.NRGBA, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 64000000 {
		return nil, errors.New(tr.imageTooLarge)
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	s := resize(im, 2400)
	if format == "jpeg" {
		s = orient(s, orientation(b))
	}
	return s, nil
}

func readLimit(path string, limit int64) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, errors.New(tr.invalidFile)
	}
	return os.ReadFile(path)
}

// Read just TIFF tag 0x112 from the JPEG APP1 header.
func orientation(b []byte) int {
	i := bytes.Index(b, []byte("Exif\x00\x00"))
	if i < 0 {
		return 1
	}
	b = b[i+6:]
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	if string(b[:2]) == "MM" {
		order = binary.BigEndian
	}
	pos := int(order.Uint32(b[4:]))
	if pos < 8 || pos > len(b)-2 {
		return 1
	}
	n := int(order.Uint16(b[pos:]))
	pos += 2
	for ; n > 0 && pos <= len(b)-12; n-- {
		if order.Uint16(b[pos:]) == 274 {
			return int(order.Uint16(b[pos+8:]))
		}
		pos += 12
	}
	return 1
}
func orient(s *image.NRGBA, n int) *image.NRGBA {
	if n < 2 || n > 8 {
		return s
	}
	w, h := s.Rect.Dx(), s.Rect.Dy()
	if n >= 5 {
		w, h = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := x, y
			if n == 2 || n == 3 || n == 6 || n == 7 {
				u = w - 1 - x
			}
			if n == 3 || n == 4 || n == 7 || n == 8 {
				v = h - 1 - y
			}
			if n >= 5 {
				u, v = v, u
			}
			out.SetNRGBA(x, y, s.NRGBAAt(u, v))
		}
	}
	return out
}
func encodePNG(src image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, src)
	return b.Bytes(), err
}

type settings struct {
	Clean, Noise, Strength int

	Tone int
}

var neutral = settings{Strength: 100}
var normal = settings{Clean: 14, Noise: 2, Strength: 108}

type level [3]float64

func interpolate(a, b level, k float64) level {
	return level{a[0] + k*(b[0]-a[0]), a[1] + k*(b[1]-a[1]), a[2] + k*(b[2]-a[2])}
}

// Sample the lightest paper in overlapping regions. A local estimate for each
// channel handles warm lighting and shadows without desaturating blue ink.
func paper(src *image.NRGBA) (int, int, []level) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	step := max(16, max(w, h)/12)
	nx, ny := (w+step-1)/step+1, (h+step-1)/step+1
	grid := make([]level, nx*ny)
	for j := range ny {
		for i := range nx {
			var hist [3][256]int
			count := 0
			for y := max(0, j*step-step); y < min(h, j*step+step); y += 2 {
				for x := max(0, i*step-step); x < min(w, i*step+step); x += 2 {
					p := src.NRGBAAt(x, y)
					if p.A < 240 {
						continue
					}
					hist[0][p.R]++
					hist[1][p.G]++
					hist[2][p.B]++
					count++
				}
			}
			for k := range 3 {
				cut := count / 8
				for v := 255; v >= 100; v-- {
					cut -= hist[k][v]
					if cut < 0 || v == 100 || count == 0 {
						grid[j*nx+i][k] = float64(v)
						break
					}
				}
			}
		}
	}
	return step, nx, grid
}

// Output is straight-alpha. Estimate how much ink contributed to each pixel,
// then remove the paper contribution from RGB to avoid a white fringe.
func process(src *image.NRGBA, opt settings) *image.NRGBA {
	if opt.Clean == 0 {
		return keepPaper(src, opt)
	}
	dst := image.NewNRGBA(src.Rect)
	step, nx, grid := paper(src)
	threshold := float64(opt.Clean)
	for y := 0; y < src.Rect.Dy(); y++ {
		j := y / step * nx
		fy := float64(y%step) / float64(step)
		for x := 0; x < src.Rect.Dx(); x++ {
			idx := src.PixOffset(x, y)
			p := src.Pix[idx : idx+4]
			if p[3] == 0 {
				continue
			}
			i := j + x/step
			fx := float64(x%step) / float64(step)
			base := interpolate(interpolate(grid[i], grid[i+1], fx), interpolate(grid[i+nx], grid[i+nx+1], fx), fy)
			var ink level
			for c := range 3 {
				ink[c] = max(0, 255-255*float64(p[c])/base[c])
			}
			peak := max(ink[0], ink[1], ink[2])
			switch opt.Tone {
			case 1: // Blue and violet inks. Suppress red and black pixels.
				chroma := min(ink[0]-ink[2], ink[1]-ink[2])
				if chroma < max(4, threshold*.5) {
					continue
				}
				peak = min(peak, chroma*3)
				ink = level{peak, peak * .72, 0}
			case 2: // Neutral ink on aged paper.
				peak = min(ink[0], ink[1], ink[2])
				ink = level{peak, peak, peak}
			}
			if peak <= threshold {
				continue
			}
			// Smooth cutoff removes JPEG noise without turning faint strokes into hard edges.
			alpha := min(1, (peak-threshold)/(255-threshold)*float64(opt.Strength)/100)
			if peak > threshold+26 {
				alpha = min(1, peak/255*float64(opt.Strength)/100)
			}
			if peak > threshold+12 && peak <= threshold+26 {
				alpha += (peak - threshold - 12) / 14 * (min(1, peak/255*float64(opt.Strength)/100) - alpha)
			}
			for c := range 3 {
				dst.Pix[idx+c] = uint8(255.5 - 255*ink[c]/peak)
			}
			dst.Pix[idx+3] = uint8(alpha*float64(p[3]) + .5)
		}
	}
	if opt.Noise > 0 {
		despeckle(dst, opt.Noise)
	}
	return dst
}

// Suppress isolated islands; preserve long and very thin strokes.
func despeckle(b *image.NRGBA, noise int) {
	w, h := b.Rect.Dx(), b.Rect.Dy()
	seen := make([]bool, w*h)
	minArea := max(2, noise*max(1, w*h/320000))
	q := make([]int, 0, 256)
	for i := 0; i < w*h; i++ {
		if seen[i] || b.Pix[i*4+3] < 10 {
			continue
		}
		q = append(q[:0], i)
		seen[i] = true
		for n := 0; n < len(q); n++ {
			x, y := q[n]%w, q[n]/w
			for v := max(0, y-1); v <= min(y+1, h-1); v++ {
				for u := max(0, x-1); u <= min(x+1, w-1); u++ {
					z := v*w + u
					if !seen[z] && b.Pix[4*z+3] >= 10 {
						seen[z] = true
						q = append(q, z)
					}
				}
			}
		}
		if len(q) < minArea {
			for _, z := range q {
				b.Pix[z*4+3] = 0
			}
		}
	}
}

func inkBounds(im *image.NRGBA) (image.Rectangle, error) {
	r := im.Rect
	left, top, right, bottom := r.Max.X, r.Max.Y, -1, -1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if im.NRGBAAt(x, y).A < 16 {
				continue
			}
			left = min(left, x)
			right = max(right, x)
			top = min(top, y)
			bottom = max(bottom, y)
		}
	}
	if left > right {
		return image.Rectangle{}, errors.New(tr.noInk)
	}
	return image.Rect(left, top, right+1, bottom+1), nil
}
func trim(im *image.NRGBA) (*image.NRGBA, error) {
	r, err := inkBounds(im)
	if err != nil {
		return nil, err
	}
	return resize(im.SubImage(r), max(r.Dx(), r.Dy())), nil
}

func erase(im *image.NRGBA, center image.Point, r int) {
	for y := max(0, center.Y-r); y <= min(im.Rect.Dy()-1, center.Y+r); y++ {
		for x := max(0, center.X-r); x <= min(im.Rect.Dx()-1, center.X+r); x++ {
			if (x-center.X)*(x-center.X)+(y-center.Y)*(y-center.Y) <= r*r {
				im.SetNRGBA(x, y, color.NRGBA{})
			}
		}
	}
}
