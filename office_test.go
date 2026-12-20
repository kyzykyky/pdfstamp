package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/timzifer/cera"
)

func TestTrailingBlanks(t *testing.T) {
	d, err := loadPDF("examples/invoice.pdf")
	check(t, err)
	original := d.PDF.NumPages()
	editor := d.PDF.Edit()
	for i := 0; i < 2; i++ {
		check(t, editor.AddPage(editor.NumPages(), 595, 842))
	}
	var pdf bytes.Buffer
	check(t, editor.Save(&pdf))
	doc, err := parsePDF("test.xlsx", pdf.Bytes())
	check(t, err)
	trimmed, err := trimOverflow(context.Background(), doc)
	check(t, err)
	if trimmed.PDF.NumPages() != original {
		t.Fatal("unexpected trim", trimmed.PDF.NumPages())
	}
	// Preserve a page containing even a single tiny stroke.
	editor = doc.PDF.Edit()
	check(t, editor.Draw(editor.NumPages()-1, true, func(c *cera.Canvas) {
		c.DrawImage(cera.NewCanvasImage(fixture(t, "stamp")), cera.Rect{X0: 20, Y0: 20, X1: 20.1, Y1: 20.1})
	}))
	var visible bytes.Buffer
	check(t, editor.Save(&visible))
	again, err := parsePDF("test.xlsx", visible.Bytes())
	check(t, err)
	kept, err := trimOverflow(context.Background(), again)
	check(t, err)
	if kept != again {
		t.Fatal("nonempty final page removed")
	}
}

func TestPrintLayout(t *testing.T) {
	const prefix = `<x:worksheet xmlns:x="urn:sheet" xmlns:r="urn:embed">`
	const cells = `<x:sheetData><x:row><x:c><x:f>SUM(A1:A2)</x:f></x:c></x:row></x:sheetData>`
	for _, pr := range []string{"", "<x:sheetPr/>", `<x:sheetPr codeName="test"><x:outlinePr/></x:sheetPr>`, `<x:sheetPr><x:pageSetUpPr fitToPage="0"></x:pageSetUpPr></x:sheetPr>`} {
		for _, existing := range []string{"", `<x:pageSetup paperSize="1" orientation="landscape" scale="33" fitToWidth="3" r:id="rId1"/>`} {
			for _, mode := range []printMode{fitWidth, fitPage} {
				input := prefix + pr + cells + "<x:pageMargins/>" + existing + "<x:headerFooter/><x:rowBreaks><x:brk/></x:rowBreaks><x:colBreaks/></x:worksheet>"
				result, err := pageLayout(context.Background(), []byte(input), mode)
				check(t, err)
				var worksheet struct {
					Props []struct {
						Fit bool `xml:"fitToPage,attr"`
					} `xml:"sheetPr>pageSetUpPr"`
					Setup []struct {
						Size        string `xml:"paperSize,attr"`
						Width       string `xml:"fitToWidth,attr"`
						Height      string `xml:"fitToHeight,attr"`
						Orientation string `xml:"orientation,attr"`
					} `xml:"pageSetup"`
				}
				check(t, xml.Unmarshal(result, &worksheet))
				if len(worksheet.Props) != 1 || !worksheet.Props[0].Fit || len(worksheet.Setup) != 1 {
					t.Fatal(string(result))
				}
				a := worksheet.Setup[0]
				body := string(result)
				if a.Size != "9" || a.Width != "1" || a.Height != fmt.Sprint(int(mode)) || (existing != "" && a.Orientation != "landscape") || strings.Contains(body, "Breaks") || !strings.Contains(body, cells) || strings.Index(body, "<x:pageSetup") > strings.Index(body, "<x:headerFooter") {
					t.Fatal(body)
				}
			}
		}
	}
}

func TestWorkbookIntegration(t *testing.T) {
	path := os.Getenv("PDFSTAMP_TEST_EXCEL")
	if path == "" {
		t.Skip("set PDFSTAMP_TEST_EXCEL to a trusted local .xlsx or .xls")
	}
	original, err := os.ReadFile(path)
	check(t, err)
	scratch := t.TempDir()
	path = filepath.Join(scratch, filepath.Base(path))
	check(t, os.WriteFile(path, original, 0600))
	for _, env := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(env, scratch)
	}
	out := t.TempDir()
	if os.Getenv("PDFSTAMP_SCREENSHOTS") == "1" {
		out = "tmp/ui"
		check(t, os.MkdirAll(out, 0700))
	}
	stamp := fixture(t, "stamp")
	for _, mode := range []printMode{fitWidth, fitPage, fromWorkbook} {
		d, err := convertWorkbook(context.Background(), path, mode)
		check(t, err)
		files, err := filepath.Glob(filepath.Join(scratch, "pdfstamp-excel-*"))
		check(t, err)
		if len(files) != 0 {
			t.Fatal("temporary workbook retained", files)
		}
		n := d.PDF.NumPages()
		t.Logf("%s mode %d: %d pages", filepath.Base(path), mode, n)
		for i := range n {
			sz, err := d.size(i)
			check(t, err)
			if mode != fromWorkbook && (math.Abs(min(sz.X, sz.Y)/pt-210) > 1 || math.Abs(max(sz.X, sz.Y)/pt-297) > 1) {
				t.Fatalf("not A4: %v", sz)
			}
		}
		file := func(kind string) string {
			return filepath.Join(out, fmt.Sprintf("%s-%d-%s.pdf", filepath.Base(path), mode, kind))
		}
		check(t, d.export(file("clean")))
		d.Page = n - 1
		d.place(Placement{Img: stamp, Name: "test", W: 40 * pt, Opacity: 1, Pos: point{358, 690}, Angle: -9})
		if n > 1 {
			check(t, d.savePDF(file("page"), true))
			if !d.dirty() {
				t.Fatal("single page cleared unsaved changes")
			}
			one, err := loadPDF(file("page"))
			check(t, err)
			if one.PDF.NumPages() != 1 {
				t.Fatal("expected one page")
			}
			_, err = one.render(0, 1)
			check(t, err)
		}
		check(t, d.export(file("marked")))
		if d.dirty() {
			t.Fatal("full export should be saved")
		}
		if err := d.export(path); err == nil {
			t.Fatal("allowed workbook overwrite")
		}
	}
	after, err := os.ReadFile(path)
	check(t, err)
	if !bytes.Equal(original, after) {
		t.Fatal("source changed")
	}
}
