package main

import (
	"bytes"
	"image"
	"image/color"

	"github.com/timzifer/cera"
)

// The tutorial owns an in-memory page. The two placement targets are expressed
// in the same PDF coordinates as the labels and lines drawn below.
var (
	signatureTarget = point{167, 577}
	stampTarget     = point{423, 575}
)

func tutorialInvoice() (*Document, error) {
	fonts, err := printFonts()
	if err != nil {
		return nil, err
	}
	regular, bold := fonts[sheetLiberation][0](), fonts[sheetLiberation][1]()
	ed := cera.NewEditor()
	if err := ed.AddPage(0, 210*pt, 297*pt); err != nil {
		return nil, err
	}
	err = ed.Draw(0, true, func(c *cera.Canvas) {
		navy, gray := color.RGBA(dark), color.RGBA(muted)
		line := color.RGBA(edge)
		rule := func(y float64) {
			c.FillRect(cera.Rect{X0: 44, Y0: y, X1: 551, Y1: y + 1}, line)
		}
		c.FillRect(cera.Rect{X0: 44, Y0: 48, X1: 52, Y1: 76}, color.RGBA(blue))
		c.DrawText("PDF Stamp", 64, 70, bold, 23, navy)
		c.DrawText(tr.tourTag, 551-bold.Width(tr.tourTag, 13), 67, bold, 13, color.RGBA(green))
		rule(98)
		c.DrawText(tr.tourInvoice, 44, 167, bold, 36, navy)
		c.DrawText(tr.tourDisclaimer, 44, 201, regular, 15, gray)
		c.FillRect(cera.Rect{X0: 44, Y0: 246, X1: 551, Y1: 293}, color.RGBA(mild))
		c.DrawText(tr.tourService, 58, 276, bold, 15, navy)
		c.DrawText(tr.tourQuantity, 327, 276, bold, 15, navy)
		c.DrawText(tr.tourAmount, 537-bold.Width(tr.tourAmount, 15), 276, bold, 15, navy)
		for i, row := range [][3]string{{tr.tourItem1, "1", "120"}, {tr.tourItem2, "10", "80"}} {
			y := 328 + float64(i)*54
			c.DrawText(row[0], 58, y, regular, 17, navy)
			c.DrawText(row[1], 342, y, regular, 17, navy)
			c.DrawText(row[2], 537-regular.Width(row[2], 17), y, regular, 17, navy)
			rule(y + 19)
		}
		c.DrawText(tr.tourTotal, 327, 447, bold, 20, navy)
		c.DrawText("200", 537-bold.Width("200", 20), 447, bold, 20, navy)
		c.FillRect(cera.Rect{X0: 58, Y0: 598, X1: 276, Y1: 599}, gray)
		c.DrawText(tr.tourSignHere, 58, 624, regular, 15, gray)
		label := tr.tourStampHere
		c.DrawText(label, stampTarget.X-regular.Width(label, 15)/2, stampTarget.Y+85, regular, 15, gray)
		rule(752)
		c.DrawText("PDF Stamp   /   001", 44, 783, regular, 13, gray)
		c.DrawText("1 / 1", 524, 783, regular, 13, gray)
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = ed.Save(&buf); err != nil {
		return nil, err
	}
	return parsePDF(tr.tourFile, buf.Bytes())
}

type tourImage struct {
	asset       Asset
	source, ink *image.NRGBA
}

func loadTourImage(id, name string, width float64, strength int) (tourImage, error) {
	data, err := samples.ReadFile("examples/" + id + ".jpg")
	if err != nil {
		return tourImage{}, err
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return tourImage{}, err
	}
	src := resize(im, 720)
	opts := normal
	opts.Strength = strength
	clean, err := trim(process(src, opts))
	if err != nil {
		return tourImage{}, err
	}
	return tourImage{Asset{ID: id, Name: name, Width: width}, src, clean}, nil
}

func (im tourImage) place(at point) Placement {
	return Placement{ID: im.asset.ID, Name: im.asset.Name, Img: im.ink, Pos: at, W: im.asset.Width * pt, Opacity: 1}
}
