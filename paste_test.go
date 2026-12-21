package main

import (
	"bytes"
	"encoding/binary"
	"gioui.org/io/key"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClipboardPreview(t *testing.T) {
	b := newBench(t, 1)
	b.frame()
	reads := 0
	paste := func(c clipContent) {
		t.Helper()
		b.clipReader = func() (clipContent, error) { reads++; return c, nil }
		b.pressKey("V", key.ModShortcut)
		deadline := time.Now().Add(8 * time.Second)
		for b.pastePanel != nil && b.pastePanel.done != nil && time.Now().Before(deadline) {
			time.Sleep(8 * time.Millisecond)
			b.frame()
		}
		if b.pastePanel == nil || b.pastePanel.pic.Size().X == 0 {
			t.Fatal("preview missing", b.prompt)
		}
	}
	pdf := clipContent{path: "examples/invoice.pdf"}
	paste(pdf)
	if b.doc != nil {
		t.Fatal("opened before confirmation")
	}
	if b.gpu != nil {
		b.capture("clip-pdf")
	}
	b.pressKey(key.NameReturn, 0)
	if b.doc == nil || b.pastePanel != nil {
		t.Fatal("confirm PDF")
	}
	doc := b.doc
	paste(clipContent{path: "examples/signature.jpg"})
	b.pressKey(key.NameEscape, 0)
	if b.edit != nil || len(b.assets) != 0 || b.doc != doc {
		t.Fatal("cancel image")
	}
	data, err := os.ReadFile("examples/stamp.jpg")
	check(t, err)
	paste(clipContent{data: data})
	if b.gpu != nil {
		b.capture("clip-image")
	}
	b.click(772, 590)
	if b.edit == nil || len(b.assets) != 0 || b.doc != doc {
		t.Fatal("image should go to editor")
	}
	b.frame()
	b.click(1100, 32)
	if len(b.assets) != 1 || len(doc.Items) != 1 {
		t.Fatal("insert pasted image")
	}
	paste(pdf)
	b.pressKey(key.NameReturn, 0)
	if b.doc != doc || b.prompt != nil || doc.pendingLayout() || len(doc.Items) != 1 {
		t.Fatal("unsaved changes lost")
	}
	b.pressKey(key.NameEscape, 0)
	book := excelize.NewFile()
	defer book.Close()
	check(t, book.SetCellValue("Sheet1", "A1", "Итого"))
	path := filepath.Join(t.TempDir(), "Счёт.xlsx")
	check(t, book.SaveAs(path))
	paste(clipContent{path: path})
	if b.pastePanel.info != tr.clipExcel {
		t.Fatal("no workbook preview")
	}
	b.pressKey(key.NameEscape, 0)
	b.click(104, 233)
	b.pressKey("V", key.ModShortcut)
	if reads != 5 {
		t.Fatal("text input triggered paste")
	}
}

func TestClipboardDIB(t *testing.T) {
	for _, bits := range []int{24, 32} {
		for _, top := range []bool{true, false} {
			h := int32(2)
			if top {
				h = -h
			}
			b := make([]byte, 48)
			put := binary.LittleEndian.PutUint32
			put(b, 40)
			put(b[4:], 1)
			put(b[8:], uint32(h))
			put(b[12:], uint32(bits)<<16|1)
			copy(b[40:], []byte{0, 0, 255, 0, 255, 0, 0, 0})
			im, err := decodeDIB(b)
			check(t, err)
			if (im.Pix[0] == 255) != top || im.Pix[3] != 255 {
				t.Fatal("DIB orientation or alpha")
			}
			if bits == 32 {
				b[43] = 125
				im, err = decodeDIB(b)
				check(t, err)
				if !bytes.Contains(im.Pix, []byte{255, 0, 0, 125}) {
					t.Fatal("alpha lost")
				}
			}
			if _, err = decodeDIB(b[:47]); err == nil {
				t.Fatal("truncated DIB")
			}
		}
	}
}
