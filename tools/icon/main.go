// Regenerate the application icons with go run ./tools/icon.
package main

import (
	"bytes"
	"encoding/binary"
	xdraw "golang.org/x/image/draw"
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
	src := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := range 1024 {
		for x := range 1024 {
			a, b := float64(x)/10.24, float64(y)/10.24
			if math.Hypot(max(0, math.Abs(a-50)-30), max(0, math.Abs(b-50)-30)) > 19 {
				continue
			}
			c := color.NRGBA{R: 19, G: 41, B: 64, A: 255}
			if a > 23 && a < 72 && b > 17 && b < 81 && a-b < 39 {
				c = color.NRGBA{R: 248, G: 252, B: 255, A: 255}
			}
			if a > 55 && a < 72 && b < 34 && b > 17 && a-b < 39 {
				c = color.NRGBA{R: 188, G: 214, B: 252, A: 255}
			}
			if a > 31 && a < 50 && b > 29 && b < 34 || a > 31 && a < 58 && b > 42 && b < 46 || a > 31 && a < 45 && b > 53 && b < 57 {
				c = color.NRGBA{R: 38, G: 94, B: 215, A: 255}
			}
			if math.Hypot(a-66, b-67) < 22 {
				c = color.NRGBA{R: 19, G: 41, B: 64, A: 255}
			}
			if math.Hypot(a-66, b-67) < 18.7 {
				c = color.NRGBA{R: 112, G: 228, B: 200, A: 255}
			}
			if math.Hypot(max(0, math.Abs(a-59)-4), math.Abs(b-a-8)) < 2.8 && a > 54 && a <= 64 || math.Abs(b+a-135) < 3.3 && a > 63 && a < 78 {
				c = color.NRGBA{R: 19, G: 41, B: 64, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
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
