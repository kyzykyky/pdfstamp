package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
	"github.com/xuri/excelize/v2"
)

// BIFF8 (Excel 97–2003). Only the Workbook stream is read. Other OLE
// streams, VBA, external references and formula programs are never executed.
func readXLS(ctx context.Context, data []byte, emit func(*sheetPrint) error) error {
	bad := errors.New("поддерживается XLS формата Excel 97–2003 без пароля. Попробуйте сохранить книгу в XLSX")
	ole, err := mscfb.New(bytes.NewReader(data))
	if err != nil {
		return bad
	}
	for {
		entry, err := ole.Next()
		if err != nil {
			return bad
		}
		if !strings.EqualFold(entry.Name, "Workbook") && !strings.EqualFold(entry.Name, "Book") {
			continue
		}
		if entry.Size < 8 || entry.Size > int64(len(data)) {
			return bad
		}
		stream, err := io.ReadAll(io.LimitReader(ole, entry.Size))
		if err != nil || int64(len(stream)) != entry.Size || u16(stream) != 0x0809 || u16(stream[4:]) != 0x600 {
			return bad
		}
		return printBIFF(ctx, stream, emit)
	}
}

func u16(b []byte) int           { return int(binary.LittleEndian.Uint16(b)) }
func u32(b []byte) int           { return int(binary.LittleEndian.Uint32(b)) }
func biffFloat(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) }
func biffRK(data []byte) float64 {
	bits := binary.LittleEndian.Uint32(data)
	val := math.Float64frombits(uint64(bits&^3) << 32)
	if bits&2 != 0 {
		val = float64(int32(bits) >> 2)
	}
	if bits&1 != 0 {
		val /= 100
	}
	return val
}

type biffReader struct{ rest []byte }

func (r *biffReader) next() (int, []byte, error) {
	b := r.rest
	if len(b) < 4 || u16(b[2:]) > len(b)-4 {
		return 0, nil, errSheetData
	}
	end := 4 + u16(b[2:])
	r.rest = b[end:]
	return u16(b), b[4:end], nil
}

// A CONTINUE record has an extra encoding byte only when splitting
// character data, and can switch between compressed Unicode and UTF-16.
type biffStrings struct {
	chunk []byte
	r     *biffReader
}

func (s *biffStrings) more() error {
	id, b, err := s.r.next()
	if err != nil || id != 0x003c || len(b) == 0 {
		return errSheetData
	}
	s.chunk = b
	return nil
}
func (s *biffStrings) take(n int) ([]byte, error) {
	if n < 0 || n > 1<<20 {
		return nil, errSheetLimit
	}
	if len(s.chunk) >= n {
		b := s.chunk[:n]
		s.chunk = s.chunk[n:]
		return b, nil
	}
	buf := make([]byte, n)
	for i := 0; i < n; {
		if len(s.chunk) == 0 {
			if err := s.more(); err != nil {
				return nil, err
			}
		}
		m := copy(buf[i:], s.chunk)
		s.chunk = s.chunk[m:]
		i += m
	}
	return buf, nil
}
func (s *biffStrings) text() (string, error) {
	b, err := s.take(3)
	if err != nil {
		return "", err
	}
	count, flags := u16(b), b[2]
	tail := 0
	if flags&8 != 0 {
		b, err = s.take(2)
		if err != nil {
			return "", err
		}
		tail = 4 * u16(b)
	}
	if flags&4 != 0 {
		b, err = s.take(4)
		if err != nil {
			return "", err
		}
		tail += u32(b)
	}
	units := make([]uint16, count)
	for i := range units {
		if len(s.chunk) == 0 {
			if err := s.more(); err != nil {
				return "", err
			}
			flags, s.chunk = s.chunk[0], s.chunk[1:]
		}
		width := 1 + int(flags&1)
		if len(s.chunk) < width {
			return "", errSheetData
		}
		units[i] = uint16(s.chunk[0])
		if width == 2 {
			units[i] |= uint16(s.chunk[1]) << 8
		}
		s.chunk = s.chunk[width:]
	}
	_, err = s.take(tail)
	return string(utf16.Decode(units)), err
}

type biffBook struct {
	styles    []sheetStyle
	formats   []int
	custom    map[int]string
	shared    []string
	formatIDs map[int]int
	formatter *excelize.File
}

func printBIFF(ctx context.Context, data []byte, emit func(*sheetPrint) error) error {
	r := biffReader{data}
	book := &biffBook{custom: make(map[int]string), formatIDs: make(map[int]int)}
	defer func() {
		if book.formatter != nil {
			book.formatter.Close()
		}
	}()
	var fonts []sheetStyle
	var offsets []int
	areas := make(map[int]gridRange)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, b, err := r.next()
		if err != nil {
			return err
		}
		if id == 0xa {
			break
		}
		switch id {
		case 0x002f:
			return errors.New("XLS защищён паролем")
		case 0x0085: // BOUNDSHEET
			if len(b) < 8 || len(offsets) >= 1024 {
				return errSheetData
			}
			off := -1
			if b[4]&3 == 0 && b[5] == 0 {
				off = u32(b)
				if off < 0 || off >= len(data) {
					return errSheetData
				}
			}
			offsets = append(offsets, off)
		case 0x0018: // Built-in Print_Area, single ptgArea3d
			if len(b) >= 16 && u16(b)&0x20 != 0 && b[3] == 1 && b[15] == 6 {
				if len(b) < 27 || u16(b[4:]) != 11 || b[16]&0x3f != 0x3b {
					return errors.New("сложная область печати XLS. Используйте офисную программу")
				}
				areas[u16(b[8:])-1] = biffArea(b[19:])
			}
		case 0x00fc: // SST
			if len(b) < 8 {
				return errSheetData
			}
			n := u32(b[4:])
			if n > maxSheetCells || n < 0 {
				return errSheetLimit
			}
			ss := biffStrings{b[8:], &r}
			for range n {
				text, err := ss.text()
				if err != nil {
					return err
				}
				book.shared = append(book.shared, text)
			}
		case 0x0031:
			if len(b) < 8 || len(fonts) > 4096 {
				return errSheetData
			}
			if len(fonts) == 4 {
				fonts = append(fonts, sheetStyle{})
			}
			st := sheetStyle{size: float64(u16(b)) / 20}
			if len(b) >= 16 {
				n := int(b[14])
				step := 1 + int(b[15]&1)
				if 16+n*step > len(b) {
					return errSheetData
				}
				units := make([]uint16, n)
				for i := range n {
					off := 16 + i*step
					units[i] = uint16(b[off])
					if step == 2 {
						units[i] |= uint16(b[off+1]) << 8
					}
				}
				st.family = printFamily(string(utf16.Decode(units)))
			}
			if u16(b[6:]) >= 600 {
				st.face |= 1
			}
			if u16(b[2:])&2 != 0 {
				st.face |= 2
			}
			fonts = append(fonts, st)
		case 0x041e:
			if len(b) < 5 {
				return errSheetData
			}
			ss := biffStrings{b[2:], &r}
			code, err := ss.text()
			if err != nil {
				return err
			}
			book.custom[u16(b)] = code
		case 0x00e0: // XF
			if len(b) < 20 || len(book.styles) > 65535 {
				return errSheetData
			}
			var st sheetStyle
			if i := u16(b); i < len(fonts) {
				st = fonts[i]
			}
			st.align = []string{"", "left", "center", "right", "left", "justify", "center", "distributed"}[b[6]&7]
			st.vertical = []string{"top", "center", "bottom", "justify", "distributed", "", "", ""}[(b[6]>>4)&7]
			st.wrap = b[6]&8 != 0
			for k := range st.edges {
				st.edges[k].size = edgeWeight((u16(b[10:]) >> (4 * k)) & 15)
			}
			book.styles = append(book.styles, st)
			book.formats = append(book.formats, u16(b[2:]))
		}
	}
	for i, off := range offsets {
		if off < 0 {
			continue
		}
		s := newSheetPrint()
		if len(fonts) > 0 {
			if err := s.setNormalFont(fonts[0]); err != nil {
				return err
			}
		}
		s.area = areas[i]
		if err := book.sheet(ctx, s, data[off:]); err != nil {
			return err
		}
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}
func biffArea(b []byte) gridRange {
	return gridRange{gridPos{1 + u16(b[4:]), 1 + u16(b)}, gridPos{1 + u16(b[6:]), 1 + u16(b[2:])}}
}

// Delegate numeric and date display to the same format engine as XLSX.
// Reuse one scratch cell in memory, without writing a converted workbook.
func (book *biffBook) number(n float64, format int) (string, error) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "", errSheetData
	}
	if format == 0 {
		return localNumber(strconv.FormatFloat(n, 'f', -1, 64)), nil
	}
	if book.formatter == nil {
		book.formatter = excelize.NewFile()
	}
	f := book.formatter
	id, ok := book.formatIDs[format]
	if !ok {
		st := &excelize.Style{NumFmt: format}
		if code, found := book.custom[format]; found && format >= 164 {
			st = &excelize.Style{CustomNumFmt: &code}
		}
		var err error
		id, err = f.NewStyle(st)
		if err != nil {
			return "", err
		}
		book.formatIDs[format] = id
	}
	if err := f.SetCellFloat("Sheet1", "A1", n, -1, 64); err != nil {
		return "", err
	}
	if err := f.SetCellStyle("Sheet1", "A1", "A1", id); err != nil {
		return "", err
	}
	val, err := f.GetCellValue("Sheet1", "A1")
	return localNumber(val), err
}

func (book *biffBook) sheet(ctx context.Context, s *sheetPrint, data []byte) error {
	r := biffReader{data}
	id, _, err := r.next()
	if err != nil || id != 0x0809 {
		return errSheetData
	}
	fit := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, b, err := r.next()
		if err != nil {
			return err
		}
		switch id {
		case 0x000a:
			if !fit {
				s.fitX, s.fitY = 0, 0
			} else {
				s.zoom = 1
			}
			return nil
		case 0x0208: // ROW
			if len(b) < 14 {
				return errSheetData
			}
			h := float64(u16(b[6:])&0x7fff) / 20
			if u16(b[12:])&32 != 0 {
				h = 0
			}
			s.heights[u16(b)+1] = h
		case 0x007d: // COLINFO
			if len(b) < 10 || u16(b[2:]) > 256 {
				return errSheetData
			}
			width := s.columnWidth(float64(u16(b[4:])) / 256)
			if u16(b[8:])&1 != 0 {
				width = 0
			}
			for i := u16(b); i <= u16(b[2:]); i++ {
				s.widths[i+1] = width
			}
		case 0x00e5:
			if len(b) < 2 || len(b) < 2+8*u16(b) {
				return errSheetData
			}
			for j := range u16(b) {
				area := biffArea(b[2+j*8:])
				if !validPos(area.last) || len(s.merges) >= maxSheetCells {
					return errSheetLimit
				}
				s.merges[area.first] = area.last
			}
		case 0x0026, 0x0027, 0x0028, 0x0029:
			if len(b) < 8 {
				return errSheetData
			}
			*([]*float64{&s.left, &s.right, &s.top, &s.bottom}[id-0x26]) = biffFloat(b) * 72
		case 0x0081:
			if len(b) < 2 {
				return errSheetData
			}
			fit = u16(b)&0x100 != 0
		case 0x00a1:
			if len(b) < 12 {
				return errSheetData
			}
			if u16(b[10:])&4 == 0 {
				s.paper = u16(b)
				s.landscape = u16(b[10:])&2 == 0
				if u16(b[2:]) > 0 {
					s.zoom = float64(u16(b[2:])) / 100
				}
				s.fitX, s.fitY = u16(b[6:]), u16(b[8:])
			}
		case 0x001a, 0x001b:
			if len(b) < 2 || len(b) < 2+6*u16(b) {
				return errSheetData
			}
			for j := range u16(b) {
				ix := u16(b[2+j*6:])
				if id == 0x1a {
					s.colBreak[ix] = true
				} else {
					s.rowBreak[ix] = true
				}
			}
		case 0x00bd, 0x00be, 0x00fd, 0x0203, 0x027e, 0x0201, 0x0204, 0x0205, 0x0006, 0x00d6:
			if len(b) < 6 {
				return errSheetData
			}
			row, col := u16(b)+1, u16(b[2:])+1
			count, stride := 1, 0
			if id == 0xbd || id == 0xbe {
				stride = 2
				if id == 0xbd {
					stride = 6
				}
				count = u16(b[len(b)-2:]) + 2 - col
				if count < 1 || count > 256 || len(b) != 6+stride*count {
					return errSheetData
				}
			}
			for j := range count {
				if len(s.cells) >= maxSheetCells {
					return errSheetLimit
				}
				pos := gridPos{col + j, row}
				if !validPos(pos) {
					return errSheetData
				}
				cell, err := book.cell(&r, id, pos, b[4+stride*j:])
				if err != nil {
					return fmt.Errorf("XLS, строка %d, столбец %d: %w", row, col+j, err)
				}
				s.cells = append(s.cells, cell)
			}
		}
	}
}

func (book *biffBook) cell(r *biffReader, id int, pos gridPos, raw []byte) (sheetCell, error) {
	c := sheetCell{gridPos: pos}
	xf := u16(raw)
	if xf >= len(book.styles) {
		return c, errSheetData
	}
	c.style = &book.styles[xf]
	b := raw[2:]
	var err error
	var num float64
	switch id {
	case 0x00fd:
		if len(b) < 4 || u32(b) < 0 || u32(b) >= len(book.shared) {
			return c, errSheetData
		}
		c.text = book.shared[u32(b)]
	case 0x0204, 0x00d6:
		ss := biffStrings{b, r}
		c.text, err = ss.text()
	case 0x0205:
		if len(b) < 2 || b[1] != 0 {
			return c, errSheetData
		}
		c.text = strconv.FormatBool(b[0] != 0)
	case 0x00bd, 0x027e:
		if len(b) < 4 {
			return c, errSheetData
		}
		num, c.number = biffRK(b), true
	case 0x0203, 0x0006:
		if len(b) < 8 {
			return c, errSheetData
		}
		if id == 6 && u16(b[6:]) == 0xffff {
			switch b[0] {
			case 0:
				kind, data, e := r.next()
				if e != nil || kind != 0x207 {
					return c, errSheetData
				}
				ss := biffStrings{data, r}
				c.text, err = ss.text()
			case 1:
				c.text = strconv.FormatBool(b[2] != 0)
			case 3: // cached empty result
			default:
				return c, errors.New("ошибка сохранённого результата формулы")
			}
		} else {
			num, c.number = biffFloat(b), true
		}
	}
	if c.number {
		c.text, err = book.number(num, book.formats[xf])
	}
	return c, err
}
