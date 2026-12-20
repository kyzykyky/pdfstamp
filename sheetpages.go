package main

import (
	"bytes"
	"context"
	"errors"
	"math"

	"github.com/timzifer/cera"
)

// Calc has a minimum print scale. A very long worksheet can still span
// multiple pages at fitToHeight=1. Its PDF bookmarks identify the starts
// of the printed sheets, including when a workbook has hidden sheets.
// Preserve the actual print areas. SinglePageSheets would expose hidden data.
func onePagePerSheet(ctx context.Context, d *Document) (*Document, error) {
	n := d.PDF.NumPages()
	if n == 1 {
		return d, nil
	}
	var starts []int
	invalid := errors.New("LibreOffice не указал границы листов. Выберите «По ширине A4»")
	for _, mark := range d.PDF.Outline() {
		if mark.Target == nil || mark.Target.External {
			return nil, invalid
		}
		i := mark.Target.Page
		if i < 0 || i >= n || len(starts) > 0 && i <= starts[len(starts)-1] {
			return nil, invalid
		}
		starts = append(starts, i)
	}
	if len(starts) == 0 || starts[0] != 0 {
		return nil, invalid
	}
	return assembleSheets(ctx, d, starts)
}

// A spreadsheet with formatting far beyond the last data row can leave an
// unpainted trailing page in Calc's PDF. Do not alter the as-printed mode.
func trimOverflow(ctx context.Context, d *Document) (*Document, error) {
	var drop []int
	for i := d.PDF.NumPages() - 1; i > 0; i-- {
		painted, err := pagePainted(ctx, d, i)
		if err != nil || painted {
			break
		}
		drop = append(drop, i)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(drop) == 0 {
		return d, nil
	}
	editor := d.PDF.Edit()
	if err := editor.DeletePages(drop...); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := editor.Save(&b); err != nil {
		return nil, err
	}
	return parsePDF(d.Path, b.Bytes())
}
func pagePainted(ctx context.Context, d *Document, i int) (bool, error) {
	p, err := d.PDF.Page(i)
	if err != nil {
		return false, err
	}
	defer p.Release()
	if len(p.Annotations()) != 0 {
		return true, nil
	}
	var marks markCheck
	err = p.Run(ctx, &marks, 1, nil)
	return marks.painted, err
}

func assembleSheets(ctx context.Context, d *Document, starts []int) (*Document, error) {
	n := d.PDF.NumPages()
	if len(starts) == n {
		return d, nil
	}
	starts = append(starts, n)
	out := cera.NewEditor()
	for index, start := range starts[:len(starts)-1] {
		end := starts[index+1]
		if end == start+1 {
			if err := out.ImportPages(index, d.PDF, cera.EditPage{Index: start}); err != nil {
				return nil, err
			}
			continue
		}
		// Skip empty overflow fragments only if they have no drawing operations.
		var pages []int
		for i := start; i < end; i++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			painted, err := pagePainted(ctx, d, i)
			if err != nil {
				return nil, err
			}
			if painted {
				pages = append(pages, i)
			}
		}
		if len(pages) == 0 {
			pages = append(pages, start)
		}
		sz, err := d.size(start)
		if err != nil {
			return nil, err
		}
		if err = out.AddPage(index, sz.X, sz.Y); err != nil {
			return nil, err
		}
		cols := int(math.Ceil(math.Sqrt(float64(len(pages)))))
		width, height := sz.X/float64(cols), sz.Y/float64(cols)
		var drawErr error
		err = out.Draw(index, true, func(c *cera.Canvas) {
			for j, page := range pages {
				x, y := width*float64(j%cols), height*float64(j/cols)
				drawErr = c.DrawPage(d.PDF, page, cera.Rect{X0: x, Y0: y, X1: x + width, Y1: y + height})
				if drawErr != nil {
					return
				}
			}
		})
		if err != nil {
			return nil, err
		}
		if drawErr != nil {
			return nil, drawErr
		}
	}
	var buf bytes.Buffer
	if err := out.Save(&buf); err != nil {
		return nil, err
	}
	return parsePDF(d.Path, buf.Bytes())
}

// Test for painting at the PDF operator level. A pixel threshold could
// discard small text, light strokes or white graphics.
type markCheck struct{ painted bool }

func (m *markCheck) FillPath(*cera.Path, cera.Matrix, cera.FillRule, *cera.Paint) { m.painted = true }
func (m *markCheck) StrokePath(*cera.Path, cera.Matrix, *cera.StrokeStyle, *cera.Paint) {
	m.painted = true
}
func (m *markCheck) FillShading(*cera.Shading, cera.Matrix, *cera.Paint) { m.painted = true }
func (m *markCheck) FillTile(*cera.Tile, cera.Matrix, *cera.Paint)       { m.painted = true }
func (m *markCheck) FillGlyphs(*cera.GlyphRun, *cera.Paint)              { m.painted = true }
func (m *markCheck) DrawImage(*cera.Image, cera.Matrix, *cera.Paint)     { m.painted = true }
func (*markCheck) ClipPath(*cera.Path, cera.Matrix, cera.FillRule)       {}
func (*markCheck) ClipRect(cera.Rect, cera.Matrix)                       {}
func (*markCheck) ClipStroke(*cera.Path, cera.Matrix, *cera.StrokeStyle) {}
func (*markCheck) PopClip()                                              {}
func (*markCheck) BeginGroup(cera.Rect, cera.Matrix, *cera.Group)        {}
func (*markCheck) EndGroup()                                             {}
func (*markCheck) BeginMask(cera.Rect, cera.Matrix, *cera.SoftMask)      {}
func (*markCheck) EndMask()                                              {}
