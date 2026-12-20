package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image/color"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Excelize supplies number formats, strings, styles and formula evaluation.
// Read positions from the worksheet XML to retain styled empty cells (lines
// for signatures, table borders) without expanding the used range to a grid.
type xmlSheetLayout struct {
	Format struct {
		Width   float64  `xml:"defaultColWidth,attr"`
		Height  float64  `xml:"defaultRowHeight,attr"`
		Hidden  bool     `xml:"zeroHeight,attr"`
		Descent *float64 `xml:"dyDescent,attr"`
	} `xml:"sheetFormatPr"`
	Columns []struct {
		First  int      `xml:"min,attr"`
		Last   int      `xml:"max,attr"`
		Width  *float64 `xml:"width,attr"`
		Hidden bool     `xml:"hidden,attr"`
	} `xml:"cols>col"`
	Rows []struct {
		Index   int      `xml:"r,attr"`
		Descent *float64 `xml:"dyDescent,attr"`
		Height  *float64 `xml:"ht,attr"`
		Hidden  bool     `xml:"hidden,attr"`
		Cells   []struct {
			Ref     string    `xml:"r,attr"`
			Style   int       `xml:"s,attr"`
			Type    string    `xml:"t,attr"`
			Formula *struct{} `xml:"f"`
			Value   string    `xml:"v"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
	Merge []struct {
		Ref string `xml:"ref,attr"`
	} `xml:"mergeCells>mergeCell"`
	Margins *struct {
		Left   float64 `xml:"left,attr"`
		Right  float64 `xml:"right,attr"`
		Top    float64 `xml:"top,attr"`
		Bottom float64 `xml:"bottom,attr"`
	} `xml:"pageMargins"`
	Setup struct {
		Orientation string `xml:"orientation,attr"`
		Paper       int    `xml:"paperSize,attr"`
		Scale       int    `xml:"scale,attr"`
		FitX        *int   `xml:"fitToWidth,attr"`
		FitY        *int   `xml:"fitToHeight,attr"`
	} `xml:"pageSetup"`
	Page struct {
		Fit bool `xml:"fitToPage,attr"`
	} `xml:"sheetPr>pageSetUpPr"`
	Center struct {
		X bool `xml:"horizontalCentered,attr"`
		Y bool `xml:"verticalCentered,attr"`
	} `xml:"printOptions"`
	RowsBreak []struct {
		ID int `xml:"id,attr"`
	} `xml:"rowBreaks>brk"`
	ColsBreak []struct {
		ID int `xml:"id,attr"`
	} `xml:"colBreaks>brk"`
}

func readXLSX(ctx context.Context, data []byte, emit func(*sheetPrint) error) error {
	if _, err := prepareWorkbook(ctx, data, fromWorkbook); err != nil {
		return err
	}
	book, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit: 512 << 20, UnzipXMLSizeLimit: 512 << 20, MaxCalcIterations: 100,
	})
	if err != nil {
		return err
	}
	defer book.Close()
	part := func(name string, dst any) error {
		raw, _ := book.Pkg.Load(name)
		body, ok := raw.([]byte)
		if !ok {
			return errSheetData
		}
		if len(body) > 32<<20 {
			return errSheetLimit
		}
		return xml.Unmarshal(body, dst)
	}
	var rels struct {
		Links []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Type   string `xml:"Type,attr"`
		} `xml:"Relationship"`
	}
	if err := part("xl/_rels/workbook.xml.rels", &rels); err != nil {
		return err
	}
	parts := make(map[string]string)
	for _, rel := range rels.Links {
		if !strings.HasSuffix(rel.Type, "/worksheet") {
			continue
		}
		name := strings.TrimPrefix(path.Clean(rel.Target), "/")
		if !strings.HasPrefix(rel.Target, "/") {
			name = path.Join("xl", name)
		}
		parts[rel.ID] = name
	}
	areas := make(map[string]gridRange)
	for _, def := range book.GetDefinedName() {
		if !strings.EqualFold(strings.TrimPrefix(def.Name, "_xlnm."), "Print_Area") {
			continue
		}
		name, ref, ok := strings.Cut(def.RefersTo, "!")
		if !ok {
			return errors.New("не удалось определить область печати")
		}
		name = strings.ReplaceAll(strings.Trim(name, "'"), "''", "'")
		area, err := parseSheetRange(ref)
		if err != nil {
			return errors.New("для встроенной печати нужна одна прямоугольная область на листе")
		}
		areas[name] = area
	}
	if book.WorkBook == nil {
		return errSheetData
	}
	defaultStyle, err := book.GetStyle(0)
	if err != nil {
		return err
	}
	normal := xlsxNormalFont(book)
	initial := excelStyle(defaultStyle)
	if defaultStyle.Font == nil {
		initial.family, initial.face, initial.size = normal.family, normal.face, normal.size
	}
	styles := map[int]*sheetStyle{0: initial}
	for _, sheet := range book.WorkBook.Sheets.Sheet {
		if err := ctx.Err(); err != nil {
			return err
		}
		if sheet.State == "hidden" || sheet.State == "veryHidden" {
			continue
		}
		name, ok := parts[sheet.ID]
		if !ok {
			return errors.New("в книге есть лист, для печати которого нужна офисная программа")
		}
		var info xmlSheetLayout
		if err := part(name, &info); err != nil {
			return err
		}
		s := newSheetPrint()
		if err := s.setNormalFont(normal); err != nil {
			return err
		}
		s.area = areas[sheet.Name]
		if err := info.layout(s); err != nil {
			return err
		}
		if err := info.readCells(ctx, s, book, sheet.Name, styles); err != nil {
			return err
		}
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// In 1C files, applyFont="false" on cell XF 0 means "inherit".
// GetStyle(0) can therefore have no font even with an explicit Normal font.
func xlsxNormalFont(book *excelize.File) sheetStyle {
	normal := sheetStyle{family: sheetCalibri, size: 11}
	styles := book.Styles
	if styles == nil || styles.Fonts == nil {
		return normal
	}
	xfIndex, fontIndex := 0, 0
	if styles.CellStyles != nil {
		for _, named := range styles.CellStyles.CellStyle {
			if named != nil && ((named.BuiltInID != nil && *named.BuiltInID == 0) || strings.EqualFold(named.Name, "Normal")) {
				xfIndex = named.XfID
				break
			}
		}
	}
	if xfs := styles.CellStyleXfs; xfs != nil && xfIndex >= 0 && xfIndex < len(xfs.Xf) {
		if id := xfs.Xf[xfIndex].FontID; id != nil {
			fontIndex = *id
		}
	}
	if fontIndex < 0 || fontIndex >= len(styles.Fonts.Font) {
		return normal
	}
	f := styles.Fonts.Font[fontIndex]
	if f.Name != nil && f.Name.Val != nil {
		normal.family = printFamily(*f.Name.Val)
	}
	if f.Sz != nil && f.Sz.Val != nil {
		normal.size = *f.Sz.Val
	}
	if f.B != nil && (f.B.Val == nil || *f.B.Val) {
		normal.face |= 1
	}
	if f.I != nil && (f.I.Val == nil || *f.I.Val) {
		normal.face |= 2
	}
	return normal
}

func parseSheetRange(ref string) (gridRange, error) {
	a, b, ok := strings.Cut(strings.ReplaceAll(ref, "$", ""), ":")
	if !ok {
		b = a
	}
	x, y, e := excelize.CellNameToCoordinates(a)
	x2, y2, e2 := excelize.CellNameToCoordinates(b)
	area := gridRange{gridPos{x, y}, gridPos{x2, y2}}
	if e != nil || e2 != nil || x2 < x || y2 < y {
		return area, errSheetData
	}
	if !validPos(area.last) {
		return area, errSheetLimit
	}
	return area, nil
}

// Excel's x14ac:dyDescent marks rows laid out on a 96 dpi pixel grid.
// Other exporters (including 1C) store fractional point heights directly.
func rowPoints(height float64, pixelGrid bool) float64 {
	const pixel = 72.0 / 96
	if pixelGrid && height >= pixel {
		return math.Floor(height/pixel) * pixel
	}
	return height
}

func (info *xmlSheetLayout) layout(s *sheetPrint) error {
	if m := info.Margins; m != nil {
		s.left, s.right, s.top, s.bottom = m.Left*72, m.Right*72, m.Top*72, m.Bottom*72
	}
	ps := info.Setup
	s.paper, s.landscape = ps.Paper, ps.Orientation == "landscape"
	s.centerX, s.centerY = info.Center.X, info.Center.Y
	if info.Page.Fit {
		s.fitX, s.fitY = 1, 1
		if ps.FitX != nil {
			s.fitX = *ps.FitX
		}
		if ps.FitY != nil {
			s.fitY = *ps.FitY
		}
	} else if ps.Scale > 0 {
		s.zoom = float64(ps.Scale) / 100
	}
	for _, b := range info.ColsBreak {
		s.colBreak[b.ID] = true
	}
	for _, b := range info.RowsBreak {
		s.rowBreak[b.ID] = true
	}
	if info.Format.Width > 0 {
		s.defaultWidth = s.columnWidth(info.Format.Width)
	}
	if info.Format.Height > 0 {
		s.defaultHeight = rowPoints(info.Format.Height, info.Format.Descent != nil)
	}
	cols := 0
	for _, c := range info.Columns {
		if c.First < 1 || c.Last < c.First || c.Last > 16384 {
			return errSheetData
		}
		cols += c.Last - c.First + 1
		if cols > maxSheetCells {
			return errSheetLimit
		}
		width := s.defaultWidth
		if c.Width != nil {
			width = s.columnWidth(*c.Width)
		}
		if c.Hidden {
			width = 0
		}
		for i := c.First; i <= min(c.Last, maxSheetCols); i++ {
			s.widths[i] = width
		}
	}
	for _, m := range info.Merge {
		area, err := parseSheetRange(m.Ref)
		if err != nil {
			return err
		}
		s.merges[area.first] = area.last
	}
	return nil
}

func (info *xmlSheetLayout) readCells(ctx context.Context, s *sheetPrint, book *excelize.File, name string, styles map[int]*sheetStyle) error {
	defaultHeight := s.defaultHeight
	if info.Format.Hidden {
		s.defaultHeight = 0
	}
	rowIndex := 0
	for _, row := range info.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		rowIndex++
		if row.Index != 0 {
			rowIndex = row.Index
		}
		h := defaultHeight
		if row.Height != nil {
			h = rowPoints(*row.Height, row.Descent != nil)
		}
		if row.Hidden {
			h = 0
		}
		s.heights[rowIndex] = h
		if h == 0 {
			continue
		}
		col := 0
		for _, c := range row.Cells {
			col++
			ref := c.Ref
			if ref != "" {
				x, y, err := excelize.CellNameToCoordinates(ref)
				if err != nil || y != rowIndex {
					return errSheetData
				}
				col = x
			} else {
				ref, _ = excelize.CoordinatesToCellName(col, rowIndex)
			}
			value := c.Value != "" || c.Type == "inlineStr" || c.Formula != nil
			if !value && c.Style == 0 {
				continue
			}
			if w, ok := s.widths[col]; ok && w == 0 {
				continue
			}
			if a := s.area; a.first.col != 0 && (col < a.first.col || col > a.last.col || rowIndex < a.first.row || rowIndex > a.last.row) {
				continue
			}
			pos := gridPos{col, rowIndex}
			if !validPos(pos) || len(s.cells) >= maxSheetCells {
				return errSheetLimit
			}
			style := styles[c.Style]
			if style == nil {
				st, err := book.GetStyle(c.Style)
				if err != nil {
					return err
				}
				style = excelStyle(st)
				if st.Font == nil {
					style.size, style.family, style.face = s.normal.size, s.normal.family, s.normal.face
				}
				styles[c.Style] = style
			}
			cell := sheetCell{gridPos: pos, style: style, number: c.Type == "" || c.Type == "n"}
			if value {
				var err error
				if c.Type == "e" {
					return fmt.Errorf("ошибка в ячейке %s. Проверьте формулы в книге", ref)
				}
				if c.Formula != nil && c.Value == "" {
					cell.text, err = book.CalcCellValue(name, ref)
					if _, parseErr := strconv.ParseFloat(strings.ReplaceAll(cell.text, ",", ""), 64); parseErr == nil {
						cell.number = true
					}
					if err != nil {
						return fmt.Errorf("не удалось вычислить %s. Пересчитайте книгу в Excel или LibreOffice", ref)
					}
				} else {
					cell.text, err = book.GetCellValue(name, ref)
					if err != nil {
						return err
					}
				}
				if cell.number {
					cell.text = localNumber(cell.text)
				}
			}
			s.cells = append(s.cells, cell)
		}
	}
	return nil
}

func localNumber(v string) string {
	// Only localize ordinary decimal formats. Preserve dates, codes, custom
	// currencies and text literals exactly as returned by the formatter.
	if strings.Trim(v, "-+0123456789.,") != "" || strings.Count(v, ".") > 1 {
		return v
	}
	return strings.NewReplacer(",", "\u00a0", ".", ",").Replace(v)
}

func sheetColor(rgb string) color.RGBA {
	rgb = strings.TrimPrefix(rgb, "#")
	if len(rgb) == 8 {
		rgb = rgb[2:]
	}
	v, e := strconv.ParseUint(rgb, 16, 24)
	if len(rgb) != 6 || e != nil {
		return color.RGBA{}
	}
	return color.RGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255}
}
func excelStyle(st *excelize.Style) *sheetStyle {
	s := &sheetStyle{}
	if f := st.Font; f != nil {
		s.family = printFamily(f.Family)
		s.size = f.Size
		if f.Bold {
			s.face |= 1
		}
		if f.Italic {
			s.face |= 2
		}
		s.fg = sheetColor(f.Color)
	}
	if a := st.Alignment; a != nil {
		s.align, s.vertical, s.wrap = a.Horizontal, a.Vertical, a.WrapText
	}
	if f := st.Fill; f.Pattern > 0 && len(f.Color) > 0 {
		s.bg = sheetColor(f.Color[0])
	}
	for _, line := range st.Border {
		for i, side := range []string{"left", "right", "top", "bottom"} {
			if line.Type == side && line.Style > 0 {
				s.edges[i] = cellEdge{edgeWeight(line.Style), sheetColor(line.Color)}
			}
		}
	}
	return s
}
