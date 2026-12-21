package main

import (
	"encoding/binary"
	"errors"
	"image"
)

// A packed Windows DIB has no BMP file header. Convert common BGR(A) rows
// directly, including top-down screenshots and older all-zero reserved bytes.
func decodeDIB(data []byte) (*image.NRGBA, error) {
	invalid := errors.New(tr.invalidFile)
	if len(data) < 40 {
		return nil, invalid
	}
	le := binary.LittleEndian
	header := int(le.Uint32(data))
	if header < 40 || header > len(data) {
		return nil, invalid
	}
	w, h := int(int32(le.Uint32(data[4:]))), int(int32(le.Uint32(data[8:])))
	top := h < 0
	if top {
		h = -h
	}
	if w < 1 || h < 1 || int64(w)*int64(h) > 64000000 || le.Uint16(data[12:]) != 1 {
		return nil, invalid
	}
	bits := int(le.Uint16(data[14:]))
	compression := le.Uint32(data[16:])
	offset := int64(header) + 4*int64(le.Uint32(data[32:]))
	if compression == 3 {
		if header == 40 {
			offset += 12
		}
		if len(data) < 52 || le.Uint32(data[40:]) != 0xff0000 || le.Uint32(data[44:]) != 0xff00 || le.Uint32(data[48:]) != 0xff {
			return nil, invalid
		}
	} else if compression != 0 {
		return nil, invalid
	}
	if bits != 24 && bits != 32 {
		return nil, invalid
	}
	stride := (w*(bits/8) + 3) &^ 3
	if offset+int64(stride)*int64(h) > int64(len(data)) {
		return nil, invalid
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for y := 0; y < h; y++ {
		sy := h - 1 - y
		if top {
			sy = y
		}
		row := data[int(offset)+stride*sy:]
		dst := im.Pix[y*im.Stride:]
		for x := 0; x < w; x++ {
			i, j := x*(bits/8), x*4
			dst[j], dst[j+1], dst[j+2] = row[i+2], row[i+1], row[i]
			dst[j+3] = 255
			if bits == 32 {
				dst[j+3] = row[i+3]
				alpha = alpha || row[i+3] != 0
			}
		}
	}
	if bits == 32 && !alpha {
		for i := 3; i < len(im.Pix); i += 4 {
			im.Pix[i] = 255
		}
	}
	return resize(im, 2400), nil
}
