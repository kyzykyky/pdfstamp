package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/timzifer/cera"
)

// Both Excel formats feed the same sparse print model. Coordinates are one-based
// and inclusive, as in A1 references. All physical measurements use PDF points.
type gridPos struct{ col, row int }
type gridRange struct{ first, last gridPos }
type sheetStyle struct {
	family          sheetFamily
	size            float64
	face            int // bit 0 bold, bit 1 italic
	align, vertical string
	wrap            bool
	fg, bg          color.RGBA
	edges           [4]cellEdge // left, right, top, bottom
}
type cellEdge struct {
	size float64
	ink  color.RGBA
}
type sheetCell struct {
	gridPos
	style  *sheetStyle
	text   string
	number bool
}
type sheetPrint struct {
	cells                       []sheetCell
	merges                      map[gridPos]gridPos
	widths, heights             map[int]float64
	normal                      sheetStyle
	digitTwips                  float64
	defaultWidth, defaultHeight float64
	area                        gridRange
	paper                       int
	landscape, centerX, centerY bool
	left, right, top, bottom    float64
	zoom                        float64
	fitX, fitY                  int
	colBreak, rowBreak          map[int]bool
}

const (
	maxSheetRows  = 100000
	maxSheetCols  = 2048
	maxSheetCells = 300000
	maxSheetPages = 1000
)

var errSheetLimit = errors.New("слишком большой лист для встроенного конвертера. Сократите область печати или используйте офисную программу")
var errSheetData = errors.New("некорректные данные листа Excel")

func validPos(p gridPos) bool {
	return p.col >= 1 && p.col <= maxSheetCols && p.row >= 1 && p.row <= maxSheetRows
}
func newSheetPrint() *sheetPrint {
	return &sheetPrint{
		merges: make(map[gridPos]gridPos), widths: make(map[int]float64), heights: make(map[int]float64),
		digitTwips: 105, defaultWidth: 48, defaultHeight: 15, left: 36, right: 36, top: 36, bottom: 36, zoom: 1,
		colBreak: make(map[int]bool), rowBreak: make(map[int]bool),
	}
}

func convertGo(ctx context.Context, path string, data []byte, mode printMode) (doc *Document, err error) {
	// Keep a broken workbook from taking the editor and any unsaved PDF down.
	defer func() {
		if recover() != nil {
			doc = nil
			err = errSheetData
		}
		if ctx.Err() != nil {
			doc = nil
			err = ctx.Err()
		}
	}()
	ed := cera.NewEditor()
	used := 0
	emit := func(s *sheetPrint) error {
		used += len(s.cells)
		if used > maxSheetCells {
			return errSheetLimit
		}
		return s.print(ctx, ed, mode)
	}
	if strings.EqualFold(filepath.Ext(path), ".xlsx") {
		err = readXLSX(ctx, data, emit)
	} else {
		err = readXLS(ctx, data, emit)
	}
	if err != nil {
		return nil, fmt.Errorf("встроенный конвертер: %w", err)
	}
	if ed.NumPages() == 0 {
		return nil, errors.New("нет видимых данных для печати")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = ed.Save(&buf); err != nil {
		return nil, err
	}
	return parsePDF(path, buf.Bytes())
}

func (s *sheetPrint) bounds() (gridRange, error) {
	area := s.area
	if area.first.col == 0 {
		area.first = gridPos{1, 1}
		for _, c := range s.cells {
			if c.text == "" && c.style.bg.A == 0 && c.style.edges == [4]cellEdge{} {
				continue
			}
			end := s.merges[c.gridPos]
			area.last.col = max(area.last.col, c.col, end.col)
			area.last.row = max(area.last.row, c.row, end.row)
		}
		if area.last.col == 0 {
			return gridRange{}, nil
		}
	}
	if !validPos(area.first) || !validPos(area.last) || area.last.row < area.first.row || area.last.col < area.first.col {
		return gridRange{}, errSheetLimit
	}
	return area, nil
}

func (s *sheetPrint) paperSize(mode printMode) (w, h float64) {
	w, h = 210*pt, 297*pt
	if mode == fromWorkbook {
		switch s.paper {
		case 1:
			w, h = 612, 792
		case 3:
			w, h = 792, 1224
		case 5:
			w, h = 612, 1008
		case 8:
			w, h = 297*pt, 420*pt
		case 11:
			w, h = 148*pt, 210*pt
		}
	}
	if s.landscape {
		w, h = h, w
	}
	return
}

// Prefix sums include hidden cells as zero-width intervals. A group of merged
// rows/columns moves together when a page would split it.
type printAxis struct {
	offsets     []float64
	groups      map[int]int
	first, last int
	breaks      map[int]bool
}

func newPrintAxis(first, last int, def float64, values map[int]float64, breaks map[int]bool) (printAxis, error) {
	a := printAxis{make([]float64, last+1), make(map[int]int), first, last, breaks}
	for i := first; i <= last; i++ {
		size, ok := values[i]
		if !ok {
			size = def
		}
		if !(size >= 0 && size <= 10000) {
			return a, errSheetData
		}
		a.offsets[i] = a.offsets[i-1] + size
	}
	return a, nil
}
func (a printAxis) extent() float64 { return a.offsets[a.last] }
func (a printAxis) group(start, end int) {
	start, end = max(start, a.first), min(end, a.last)
	if end > start {
		a.groups[start] = max(end, a.groups[start])
	}
}

type pageBand struct{ first, last int }

func (a printAxis) split(limit float64, manual bool) ([]pageBand, error) {
	var bands []pageBand
	start := a.first
	for i := a.first; i <= a.last; {
		end := i
		for j := i; j <= end; j++ {
			end = max(end, a.groups[j])
		}
		if a.offsets[end]-a.offsets[start-1] > limit+.01 && a.offsets[i-1] > a.offsets[start-1] {
			bands = append(bands, pageBand{start, i - 1})
			start = i
		}
		if manual && a.breaks[end] && a.offsets[end] > a.offsets[start-1] {
			bands = append(bands, pageBand{start, end})
			start = end + 1
		}
		if len(bands) > maxSheetPages {
			return nil, errSheetLimit
		}
		i = end + 1
	}
	if start <= a.last && a.offsets[a.last] > a.offsets[start-1] {
		bands = append(bands, pageBand{start, a.last})
	}
	return bands, nil
}

// Some exporters repeat the same border for every constituent cell. Keep
// only the perimeter of a merge, including rules stored at the far edge.
func (s *sheetPrint) combineMerges() error {
	if len(s.merges) == 0 {
		return nil
	}
	byPos := make(map[gridPos]*sheetCell, len(s.cells))
	for i := range s.cells {
		byPos[s.cells[i].gridPos] = &s.cells[i]
	}
	budget := maxSheetCells * 4
	var combined []sheetCell
	for start, end := range s.merges {
		if !validPos(start) || !validPos(end) || end.col < start.col || end.row < start.row {
			return errSheetData
		}
		budget -= (end.col - start.col + 1) * (end.row - start.row + 1)
		if budget < 0 {
			return errSheetLimit
		}
		var style sheetStyle
		cell := sheetCell{gridPos: start}
		if anchor := byPos[start]; anchor != nil {
			cell = *anchor
			style = *anchor.style
		}
		for y := start.row; y <= end.row; y++ {
			for x := start.col; x <= end.col; x++ {
				pos := gridPos{x, y}
				v := byPos[pos]
				if v == nil {
					continue
				}
				for side, outer := range [4]bool{x == start.col, x == end.col, y == start.row, y == end.row} {
					if outer && v.style.edges[side].size > style.edges[side].size {
						style.edges[side] = v.style.edges[side]
					}
				}
				delete(byPos, pos)
			}
		}
		cell.style = &style
		combined = append(combined, cell)
	}
	for _, c := range s.cells {
		if byPos[c.gridPos] != nil {
			combined = append(combined, c)
		}
	}
	s.cells = combined
	return nil
}

func (s *sheetPrint) print(ctx context.Context, ed *cera.Editor, mode printMode) error {
	if err := s.combineMerges(); err != nil {
		return err
	}
	bounds, err := s.bounds()
	if err != nil || bounds.first.col == 0 {
		return err
	}
	x, err := newPrintAxis(bounds.first.col, bounds.last.col, s.defaultWidth, s.widths, s.colBreak)
	if err != nil {
		return err
	}
	y, err := newPrintAxis(bounds.first.row, bounds.last.row, s.defaultHeight, s.heights, s.rowBreak)
	if err != nil {
		return err
	}
	if x.extent() == 0 || y.extent() == 0 {
		return nil
	}
	for p, q := range s.merges {
		x.group(p.col, q.col)
		y.group(p.row, q.row)
	}
	w, h := s.paperSize(mode)
	aw, ah := w-s.left-s.right, h-s.top-s.bottom
	if !(aw > 10 && aw <= w && ah > 10 && ah <= h && s.left >= 0 && s.top >= 0 && s.right >= 0 && s.bottom >= 0) {
		return errors.New("проверьте поля страницы")
	}
	k := min(1, aw/x.extent())
	manual := false
	if mode == fromWorkbook {
		k = s.zoom
		manual = s.fitX == 0 && s.fitY == 0
		if s.fitX > 0 {
			k = min(k, aw*float64(s.fitX)/x.extent())
		}
		if s.fitY > 0 {
			k = min(k, ah*float64(s.fitY)/y.extent())
		}
	} else if mode == fitPage || y.extent()*k < ah*1.04 {
		k = min(k, ah/y.extent())
	}
	// Calc fits to an integer zoom percentage. Preserve finer scaling
	// for oversized tables that need a zoom below the normal 10% limit.
	if !manual && k >= .10 {
		k = math.Floor(k*100+1e-9) / 100
	}
	if !(k > 0 && k <= 4) {
		return errSheetData
	}
	cols, err := x.split(aw/k, manual)
	if err != nil {
		return err
	}
	rows, err := y.split(ah/k, manual)
	if err != nil {
		return err
	}
	if ed.NumPages()+len(cols)*len(rows) > maxSheetPages {
		return errSheetLimit
	}
	sort.SliceStable(s.cells, func(i, j int) bool {
		a, b := s.cells[i], s.cells[j]
		if a.row == b.row {
			return a.col < b.col
		}
		return a.row < b.row
	})
	fonts, err := printFonts()
	if err != nil {
		return err
	}
	for _, cb := range cols {
		start := 0
		for _, rb := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			var page []sheetCell
			hasText := false
			for start < len(s.cells) && s.cells[start].row <= rb.last {
				c := s.cells[start]
				start++
				if c.row < rb.first || c.col < cb.first || c.col > cb.last || x.offsets[c.col] == x.offsets[c.col-1] || y.offsets[c.row] == y.offsets[c.row-1] {
					continue
				}
				page = append(page, c)
				hasText = hasText || c.text != ""
			}
			if !hasText {
				continue
			}
			left, top := s.left, s.top
			dx, dy := x.offsets[cb.first-1], y.offsets[rb.first-1]
			bw, bh := x.offsets[cb.last]-dx, y.offsets[rb.last]-dy
			scale := math.Min(k, min(aw/bw, ah/bh))
			if s.centerX {
				left += (aw - bw*scale) / 2
			}
			if s.centerY {
				top += (ah - bh*scale) / 2
			}
			layout := sheetPage{xs: x.offsets, ys: y.offsets, x: left - dx*scale, y: top - dy*scale, scale: scale, firstCol: cb.first, lastCol: cb.last, lastRow: rb.last, fonts: fonts}
			n := ed.NumPages()
			if err := ed.AddPage(n, w, h); err != nil {
				return err
			}
			if err := ed.Draw(n, true, func(c *cera.Canvas) { layout.draw(c, page, s.merges) }); err != nil {
				return err
			}
		}
	}
	return nil
}
