// Regenerate the application icons with go run ./tools/icon.
package main

import (
	"bytes"
	"encoding/binary"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	src := seal()
	check(os.MkdirAll("packaging", 0755))
	file, err := os.Create("packaging/icon.png")
	check(err)
	check(png.Encode(file, src))
	check(file.Close())
	var hdr, body bytes.Buffer
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	write := func(v any) { check(binary.Write(&hdr, binary.LittleEndian, v)) }
	write([3]uint16{0, 1, uint16(len(sizes))})
	for _, n := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, n, n))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		start := body.Len()
		check(png.Encode(&body, dst))
		write([4]byte{byte(n), byte(n), 0, 0})
		write([2]uint16{1, 32})
		write([2]uint32{uint32(body.Len() - start), uint32(6 + 16*len(sizes) + start)})
	}
	check(os.WriteFile("packaging/icon.ico", append(hdr.Bytes(), body.Bytes()...), 0644))
}

// Render the seal at full resolution, then sample the same design for the ICO.
func seal() *image.NRGBA {
	src := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	blue := color.NRGBA{14, 72, 182, 255}
	paper := color.NRGBA{250, 253, 255, 255}
	for y := range 1024 {
		for x := range 1024 {
			a, b := float64(x)-511.5, float64(y)-511.5
			r, t := math.Hypot(a, b), math.Atan2(b, a)
			if r > 508 {
				continue
			}
			c := paper
			wave := math.Sin(32*t) * 22
			if (r > 453 && r < 492) || (r > 351 && r < 373) || math.Abs(r-412-wave) < 7 || math.Abs(r-412+wave) < 7 ||
				(math.Abs(b-44) < 9 && math.Abs(a) < 263) {
				c = blue
			}
			for _, sy := range []float64{-254, 254} {
				for _, sx := range []float64{-96, 0, 96} {
					size := 46.
					if sx != 0 {
						size = 28
					}
					if math.Sqrt(math.Abs(a-sx))+math.Sqrt(math.Abs(b-sy)) < math.Sqrt(size) {
						c = blue
					}
				}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	f, err := opentype.Parse(gobold.TTF)
	check(err)
	line := func(text string, w, h, cy int) {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 290, DPI: 72})
		check(err)
		defer face.Close()
		bounds, _ := font.BoundString(face, text)
		mask := image.NewNRGBA(image.Rect(0, 0, (bounds.Max.X-bounds.Min.X).Ceil()+2, (bounds.Max.Y-bounds.Min.Y).Ceil()+2))
		d := font.Drawer{Dst: mask, Src: image.NewUniform(blue), Face: face, Dot: fixed.P(1, 1).Sub(bounds.Min)}
		d.DrawString(text)
		xdraw.CatmullRom.Scale(src, image.Rect(512-w/2, cy-h/2, 512+w/2, cy+h/2), mask, mask.Bounds(), draw.Over, nil)
	}
	line("PDF", 560, 196, 436)
	line("Stamp", 518, 134, 646)
	out := image.NewNRGBA(src.Rect)
	s, c := math.Sincos(11 * math.Pi / 180)
	xdraw.CatmullRom.Transform(out, [6]float64{c, s, 512 * (1 - c - s), -s, c, 512 * (1 - c + s)}, src, src.Rect, draw.Src, nil)
	return out
}
