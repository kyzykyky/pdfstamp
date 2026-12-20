package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/timzifer/cera"
	"github.com/xuri/excelize/v2"
)

func builtInPageText(t *testing.T, d *Document, index int) string {
	t.Helper()
	page, err := d.PDF.Page(index)
	check(t, err)
	text, err := page.Text(context.Background())
	check(t, err)
	return strings.Join(strings.Fields(text.String()), "")
}

func TestGoInvoiceTypography(t *testing.T) {
	// Style 0 inherits its typeface from Normal, as in 1C exports.
	f := excelize.NewFile()
	defer f.Close()
	name, size, disabled := "Arial", 8.0, false
	f.Styles.Fonts.Font[0].Name.Val = &name
	f.Styles.Fonts.Font[0].Sz.Val = &size
	f.Styles.CellXfs.Xf[0].ApplyFont = &disabled
	check(t, f.SetCellValue("Sheet1", "A1", "Итого"))
	check(t, f.SetColWidth("Sheet1", "A", "D", 3.5))
	var data bytes.Buffer
	check(t, f.Write(&data))
	var got *sheetPrint
	check(t, readXLSX(context.Background(), data.Bytes(), func(s *sheetPrint) error { got = s; return nil }))
	if got == nil || len(got.cells) != 1 {
		t.Fatal("missing test cell")
	}
	if got.normal.family != sheetArial || got.cells[0].style.size != 8 || got.widths[1] != 15.6 {
		t.Fatalf("unexpected font or width %+v, %.2f", got.normal, got.widths[1])
	}
	// Measure both the native and bundled font even on machines with Arial.
	fonts, err := printFonts()
	check(t, err)
	for _, family := range []sheetFamily{sheetArial, sheetLiberation} {
		for i := range 4 {
			face := fonts[family][i]()
			if w := face.Width("0", 8); w < 4.43 || w > 4.47 {
				t.Fatalf("digit width %.3f", w)
			}
			if face.Width("Счёт на оплату", 9) <= 0 {
				t.Fatal("missing Cyrillic")
			}
		}
	}
	if rowPoints(11.1, true) != 10.5 || rowPoints(11.1, false) != 11.1 || rowPoints(12.95, true) != 12.75 {
		t.Fatal("row height rounding")
	}
}

func TestGoTableRules(t *testing.T) {
	thin := cellEdge{size: edgeWeight(1), ink: sheetBlack}
	medium := cellEdge{size: edgeWeight(2), ink: sheetBlack}
	if thin.size != .75 || medium.size != 1.75 {
		t.Fatal("incorrect stroke weight")
	}
	rules := mergeRules([]sheetRule{
		{cellEdge: thin, from: 20, to: 35, at: 14},
		{cellEdge: thin, from: 3, to: 20, at: 14},
		{cellEdge: thin, from: 3, to: 20, at: 14},
		{cellEdge: thin, from: 37, to: 45, at: 14},
		{cellEdge: medium, from: 45, to: 50, at: 14},
		{cellEdge: medium, from: 35, to: 50, at: 14, vertical: true},
	})
	if len(rules) != 4 || rules[0].from != 3 || rules[0].to != 35 || !rules[3].vertical {
		t.Fatal(rules)
	}
}

func TestGoFontPermissions(t *testing.T) {
	font := make([]byte, 38)
	binary.BigEndian.PutUint16(font[4:], 1)
	copy(font[12:], "OS/2")
	binary.BigEndian.PutUint32(font[20:], 28)
	binary.BigEndian.PutUint32(font[24:], 10)
	for flags, want := range map[uint16]bool{0: true, 4: true, 8: true, 2: false, 0x0100: false, 0x0200: false} {
		binary.BigEndian.PutUint16(font[36:], flags)
		if allowsFontSubset(font) != want {
			t.Fatalf("flags %x", flags)
		}
	}
	if allowsFontSubset(font[:20]) {
		t.Fatal("incomplete font")
	}
}

func TestGoConverter(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Sheet1"
	check(t, f.MergeCell(sheet, "A1", "D1"))
	check(t, f.SetCellValue(sheet, "A1", "Счёт на оплату"))
	check(t, f.SetCellValue(sheet, "A2", "СкрытаяСтрока"))
	check(t, f.SetRowVisible(sheet, 2, false))
	check(t, f.SetCellValue(sheet, "B3", "СкрытыйСтолбец"))
	check(t, f.SetColVisible(sheet, "B", false))
	check(t, f.SetCellValue(sheet, "C3", 1234.5))
	check(t, f.SetCellValue(sheet, "C4", 15))
	check(t, f.SetCellValue(sheet, "C5", "Итого:"))
	check(t, f.SetCellFormula(sheet, "D5", "SUM(C3:C4)"))
	st, err := f.NewStyle(&excelize.Style{NumFmt: 4})
	check(t, err)
	check(t, f.SetCellStyle(sheet, "D5", "D5", st))
	check(t, f.SetCellValue(sheet, "F1", "ЗаПределами"))
	check(t, f.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Area", RefersTo: "Sheet1!$A$1:$D$5", Scope: sheet}))
	_, err = f.NewSheet("Hidden")
	check(t, err)
	check(t, f.SetCellValue("Hidden", "A1", "СкрытыйЛист"))
	check(t, f.SetSheetVisible("Hidden", false))
	var data bytes.Buffer
	check(t, f.Write(&data))
	src := filepath.Join(t.TempDir(), "Счёт.xlsx")
	check(t, os.WriteFile(src, data.Bytes(), 0600))
	o, err := selectOffice(nil, nil, "")
	check(t, err)
	if o.engine != builtIn || len(o.available()) != 1 {
		t.Fatal("Go fallback unavailable")
	}
	// Even where both external engines exist, an explicit choice of Go
	// must not try to start either of them.
	o.native = func(context.Context, string, string, printMode) ([]byte, error) {
		t.Fatal("Excel invoked")
		return nil, nil
	}
	o.calc = filepath.Join(t.TempDir(), "not-an-executable")
	for _, mode := range []printMode{fitWidth, fitPage, fromWorkbook} {
		d, err := o.convert(context.Background(), src, mode)
		check(t, err)
		if d.Path != src || d.PDF.NumPages() != 1 || !d.canExport() {
			t.Fatal("unexpected Go import")
		}
		text := builtInPageText(t, d, 0)
		if !strings.Contains(text, "Счётнаоплату") || !strings.Contains(text, "1249,50") || strings.Contains(text, "Скрыт") || strings.Contains(text, "ЗаПределами") {
			t.Fatalf("unexpected invoice %q", text)
		}
		dest := filepath.Join(t.TempDir(), "result.pdf")
		check(t, d.export(dest))
		again, err := loadPDF(dest)
		check(t, err)
		if builtInPageText(t, again, 0) != text {
			t.Fatal("text changed on save")
		}
	}
	after, err := os.ReadFile(src)
	check(t, err)
	if !bytes.Equal(data.Bytes(), after) {
		t.Fatal("source changed")
	}
}

func TestGoLongWorkbook(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	for i := 1; i <= 135; i++ {
		check(t, f.SetCellStr("Sheet1", fmt.Sprint("A", i), fmt.Sprintf("ROW%04d", i)))
	}
	_, err := f.NewSheet("Second")
	check(t, err)
	check(t, f.SetCellStr("Second", "A1", "LAST"))
	orientation := "landscape"
	check(t, f.SetPageLayout("Second", &excelize.PageLayoutOptions{Orientation: &orientation}))
	var data bytes.Buffer
	check(t, f.Write(&data))
	for _, mode := range []printMode{fitWidth, fitPage} {
		d, err := convertGo(context.Background(), "long.xlsx", data.Bytes(), mode)
		check(t, err)
		n := d.PDF.NumPages()
		if mode == fitPage && n != 2 || mode == fitWidth && n < 4 {
			t.Fatal("pagination", mode, n)
		}
		size, err := d.size(n - 1)
		check(t, err)
		if size.X < size.Y || builtInPageText(t, d, n-1) != "LAST" {
			t.Fatal("landscape worksheet missing")
		}
		var text string
		for j := 0; j < n-1; j++ {
			text += builtInPageText(t, d, j)
		}
		for i := 1; i <= 135; i++ {
			if strings.Count(text, fmt.Sprintf("ROW%04d", i)) != 1 {
				t.Fatal("missing or repeated row", i)
			}
		}
	}
}

func TestGoPrintLayout(t *testing.T) {
	s := newSheetPrint()
	a, b := gridPos{1, 1}, gridPos{4, 2}
	s.merges[a] = b
	var left, right sheetStyle
	left.edges[0].size = .5
	right.edges[1].size = 1
	s.cells = []sheetCell{{gridPos: a, text: "Счёт", style: &left}, {gridPos: gridPos{2, 1}, style: &left}, {gridPos: b, style: &right}}
	check(t, s.combineMerges())
	if len(s.cells) != 1 || s.cells[0].style.edges[1].size != 1 || left.edges[1].size != 0 {
		t.Fatal("merged borders")
	}
	ax, err := newPrintAxis(1, 8, 20, nil, map[int]bool{5: true})
	check(t, err)
	ax.group(3, 4)
	bands, err := ax.split(60, true)
	check(t, err)
	if fmt.Sprint(bands) != "[{1 2} {3 5} {6 8}]" {
		t.Fatal("split or page break", bands)
	}
	s.area = gridRange{a, gridPos{10000, 999999}}
	if err := s.print(context.Background(), cera.NewEditor(), fitPage); !errors.Is(err, errSheetLimit) {
		t.Fatal("large area", err)
	}
}

func TestGoBIFF8(t *testing.T) {
	var data bytes.Buffer
	record := func(id int, payload []byte) {
		for _, v := range []int{id, len(payload)} {
			check(t, binary.Write(&data, binary.LittleEndian, uint16(v)))
		}
		data.Write(payload)
	}
	record(0x809, []byte{0, 6, 5, 0})
	sheetPos := data.Len() + 4
	record(0x85, make([]byte, 8))
	xf := make([]byte, 20)
	xf[2] = 4
	record(0xe0, xf)
	// SST switches encoding inside a string across a CONTINUE boundary.
	record(0xfc, []byte{1, 0, 0, 0, 1, 0, 0, 0, 4, 0, 0, 'A', 'B'})
	record(0x3c, []byte{1, 0x12, 4, 0x13, 4})
	record(10, nil)
	binary.LittleEndian.PutUint32(data.Bytes()[sheetPos:], uint32(data.Len()))
	record(0x809, []byte{0, 6, 0x10, 0})
	record(0xfd, make([]byte, 10))
	num := make([]byte, 10)
	num[2] = 1
	binary.LittleEndian.PutUint32(num[6:], 12345<<2|3)
	record(0x27e, num)
	record(10, nil)
	count := 0
	err := printBIFF(context.Background(), data.Bytes(), func(s *sheetPrint) error {
		count++
		if len(s.cells) != 2 || s.cells[0].text != "ABВГ" || s.cells[1].text != "123,45" {
			t.Fatalf("XLS data %+v", s.cells)
		}
		return nil
	})
	check(t, err)
	if count != 1 {
		t.Fatal(count)
	}
}

func TestGoWorkbookFailure(t *testing.T) {
	for _, name := range []string{"bad.xls", "bad.xlsx"} {
		if _, err := convertGo(context.Background(), name, []byte("invalid"), fitWidth); err == nil {
			t.Fatal(name)
		}
	}
	f := excelize.NewFile()
	defer f.Close()
	check(t, f.SetCellFormula("Sheet1", "B2", "NONEXISTENTFUNCTION(5)"))
	var data bytes.Buffer
	check(t, f.Write(&data))
	if _, err := convertGo(context.Background(), "error.xlsx", data.Bytes(), fitWidth); err == nil || !strings.Contains(err.Error(), "B2") {
		t.Fatal("missing formula result ignored", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := convertGo(ctx, "cancel.xlsx", data.Bytes(), fitWidth); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
