package main

import (
	"cmp"
	"image/color"
	"slices"
	"strings"

	"github.com/timzifer/cera"
)

type sheetPage struct {
	xs, ys                     []float64
	x, y, scale                float64
	firstCol, lastCol, lastRow int
	fonts                      sheetFonts
}

func edgeWeight(style int) float64 {
	switch style {
	case 0:
		return 0
	case 2, 8, 10, 12, 13:
		return 1.75
	case 5, 6:
		return 2.5
	case 7:
		return .25
	default:
		return .75
	}
}

func (p sheetPage) rect(pos, end gridPos) cera.Rect {
	// Measured Calc PDF grid is about 0.1% smaller than the nominal
	// twip coordinates. Keep type sizes and stroke weights in true points.
	const gridScale = 0.999
	return cera.Rect{
		X0: (p.x + p.xs[pos.col-1]*p.scale) * gridScale, Y0: (p.y + p.ys[pos.row-1]*p.scale) * gridScale,
		X1: (p.x + p.xs[min(p.lastCol, end.col)]*p.scale) * gridScale, Y1: (p.y + p.ys[min(p.lastRow, end.row)]*p.scale) * gridScale,
	}
}

var sheetBlack = color.RGBA{A: 255}

func (p sheetPage) draw(c *cera.Canvas, cells []sheetCell, merges map[gridPos]gridPos) {
	cellRect := func(pos gridPos) cera.Rect {
		if end, ok := merges[pos]; ok {
			return p.rect(pos, end)
		}
		return p.rect(pos, pos)
	}
	// Paint in layers so that a neighbouring fill never hides half a rule.
	for _, v := range cells {
		if v.style.bg.A != 0 {
			c.FillRect(cellRect(v.gridPos), v.style.bg)
		}
	}
	var rules []sheetRule
	for _, v := range cells {
		r := cellRect(v.gridPos)
		for side, edge := range v.style.edges {
			if edge.size <= 0 {
				continue
			}
			if edge.ink.A == 0 {
				edge.ink = sheetBlack
			}
			edge.size *= p.scale
			line := sheetRule{cellEdge: edge, vertical: side < 2}
			if line.vertical {
				line.at, line.from, line.to = r.X0, r.Y0, r.Y1
				if side == 1 {
					line.at = r.X1
				}
			} else {
				line.at, line.from, line.to = r.Y0, r.X0, r.X1
				if side == 3 {
					line.at = r.Y1
				}
			}
			rules = append(rules, line)
		}
	}
	var path cera.Path
	for _, line := range mergeRules(rules) {
		path.Reset()
		lo, hi := float32(line.from-line.size/2), float32(line.to+line.size/2)
		at := float32(line.at)
		if line.vertical {
			path.MoveTo(at, lo)
			path.LineTo(at, hi)
		} else {
			path.MoveTo(lo, at)
			path.LineTo(hi, at)
		}
		c.Stroke(&path, cera.StrokeStyle{Width: line.size}, line.ink)
	}
	for i, v := range cells {
		if v.text == "" {
			continue
		}
		start := v.gridPos
		end, merged := merges[v.gridPos]
		if !merged {
			end = v.gridPos
			// A right-aligned total often starts several columns before
			// its actual cell. Stop at an occupied cell or a vertical rule.
			if !v.number && !v.style.wrap && v.style.align == "right" && v.style.edges[0].size == 0 {
				start.col = p.firstCol
				for j := i - 1; j >= 0 && cells[j].row == v.row; j-- {
					prev := cells[j]
					left := max(prev.col, merges[prev.gridPos].col)
					if prev.text != "" || prev.style.edges[1].size > 0 || prev.style.bg.A != 0 {
						start.col = min(v.col, left+1)
						break
					}
					if prev.style.edges[0].size > 0 {
						start.col = prev.col
						break
					}
				}
			}
			if v.style.align == "centerContinuous" || (!v.number && !v.style.wrap && v.style.edges[1].size == 0 && (v.style.align == "" || v.style.align == "left" || v.style.align == "general")) {
				end.col = p.lastCol
				for _, next := range cells[i+1:] {
					if next.row != v.row {
						break
					}
					if next.text != "" || next.style.edges[0].size > 0 || next.style.bg.A != 0 {
						end.col = max(v.col, next.col-1)
						break
					}
					if next.style.edges[1].size > 0 {
						end.col = next.col
						break
					}
				}
			}
		}
		p.text(c, v, p.rect(start, end))
	}
}

// Merge touching segments and shared cell edges into continuous PDF strokes.
type sheetRule struct {
	cellEdge
	at, from, to float64
	vertical     bool
}

func mergeRules(rules []sheetRule) []sheetRule {
	slices.SortFunc(rules, func(a, b sheetRule) int {
		if a.vertical != b.vertical {
			if a.vertical {
				return 1
			}
			return -1
		}
		if a.at != b.at {
			return cmp.Compare(a.at, b.at)
		}
		if a.size != b.size {
			return cmp.Compare(a.size, b.size)
		}
		return cmp.Compare(a.from, b.from)
	})
	result := rules[:0]
	for _, r := range rules {
		if n := len(result); n != 0 {
			prev := &result[n-1]
			if r.vertical == prev.vertical && r.cellEdge == prev.cellEdge && r.at == prev.at && r.from <= prev.to {
				prev.to = max(prev.to, r.to)
				continue
			}
		}
		result = append(result, r)
	}
	return result
}

func wrapPrintText(text string, f *cera.CanvasFont, size, width float64, wrap bool) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if !wrap {
		return strings.Split(text, "\n")
	}
	var lines []string
	space := f.Width(" ", size)
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		start, used := 0, 0.0
		for j, w := range words {
			l := f.Width(w, size)
			if j > start && used+l > width {
				lines = append(lines, strings.Join(words[start:j], " "))
				start, used = j, 0
			}
			used += l + space
		}
		lines = append(lines, strings.Join(words[start:], " "))
	}
	return lines
}

func (p sheetPage) text(c *cera.Canvas, v sheetCell, r cera.Rect) {
	s := v.style
	f := p.fonts[s.family][s.face]()
	base := s.size
	if base <= 0 {
		base = 11
	}
	fs := base * p.scale
	pad := min(p.scale, (r.X1-r.X0)*.07)
	w, h := r.X1-r.X0-2*pad, r.Y1-r.Y0
	if w <= 0 || h <= 0 {
		return
	}
	fg := s.fg
	if fg.A == 0 {
		fg = sheetBlack
	}
	align := s.align
	if (align == "" || align == "general") && v.number {
		align = "right"
	}
	wrap := s.wrap && !v.number
	ascent, descent := f.Metrics()
	leading := ascent - descent
	if leading <= 0 {
		ascent, leading = .9, 1.12
	}
	lines := wrapPrintText(v.text, f, fs, w, wrap)
	// First try small reductions and reflow. This avoids making a whole
	// paragraph tiny when the last word barely overflows onto an extra line.
	for n := 0; wrap && n < 5 && float64(len(lines))*leading*fs > h; n++ {
		fs *= .95
		lines = wrapPrintText(v.text, f, fs, w, true)
	}
	fs = min(fs, h/(float64(len(lines))*leading))
	for _, line := range lines {
		if width := f.Width(line, fs); width > w {
			fs *= w / width
		}
	}
	lineHeight := fs * leading
	space := max(0, h-float64(len(lines))*lineHeight)
	y := r.Y0 + fs*ascent
	switch s.vertical {
	case "top":
		y += min(pad, space*.5)
	case "center", "distributed", "justify":
		y += space * .5
	default:
		y += space - min(pad, space*.5)
	}
	for _, line := range lines {
		dx := w - f.Width(line, fs)
		x := r.X0 + pad
		switch align {
		case "right":
			x += dx
		case "center", "centerContinuous":
			x += dx * .5
		}
		if line != "" {
			c.DrawText(line, x, y, f, fs, fg)
		}
		y += lineHeight
	}
}
