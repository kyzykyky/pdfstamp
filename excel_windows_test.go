package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// Exercise real IDispatch property get/put, boolean values, method arguments
// and object reference handling even on Windows systems without Office.
func TestWindowsDispatch(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if e, ok := err.(*ole.OleError); !ok || e.Code() != 1 {
			t.Fatal(err)
		}
	}
	defer ole.CoUninitialize()
	obj, err := oleutil.CreateObject("Scripting.Dictionary")
	if err != nil {
		t.Skipf("Windows Scripting unavailable: %v", err)
	}
	defer obj.Release()
	d, err := obj.QueryInterface(ole.IID_IDispatch)
	check(t, err)
	dict := comObject{d}
	defer dict.release()
	check(t, dict.set("CompareMode", 1))
	check(t, dict.call("Add", "Проверка", true))
	count, err := dict.number("Count")
	check(t, err)
	if count != 1 {
		t.Fatal(count)
	}
	v, err := dict.invoke("Item", ole.DISPATCH_PROPERTYGET, "Проверка")
	check(t, err)
	defer v.Clear()
	if v.Value() != true {
		t.Fatal(v.Value())
	}
	if err := dict.call("NonExistent"); err == nil {
		t.Fatal("missing member accepted")
	}
}

type fakeExcel struct {
	t    *testing.T
	node string
	log  *[]string
	fail bool
}

func (a fakeExcel) record(name string, args ...any) {
	*a.log = append(*a.log, fmt.Sprintf("%s.%s%v", a.node, name, args))
}
func (a fakeExcel) child(name string, args ...any) (automation, error) {
	a.record(name, args...)
	a.node = name
	if name == "Item" {
		a.node = fmt.Sprint("Sheet", args[0])
	}
	return a, nil
}
func (a fakeExcel) release() { a.record("release") }
func (a fakeExcel) number(name string) (int, error) {
	a.record(name)
	if name == "Count" {
		return 2, nil
	}
	if name == "Visible" && a.node == "Sheet1" {
		return -1, nil
	}
	return 0, nil
}
func (a fakeExcel) set(name string, v any) error { a.record(name, v); return nil }
func (a fakeExcel) call(name string, args ...any) error {
	a.record(name, args...)
	if name == "ExportAsFixedFormat" {
		if a.fail {
			return errors.New("test export failure")
		}
		pdf, err := samples.ReadFile("examples/invoice.pdf")
		check(a.t, err)
		return os.WriteFile(args[1].(string), pdf, 0600)
	}
	return nil
}
func TestExcelPrintContract(t *testing.T) {
	for _, m := range []printMode{fitWidth, fitPage, fromWorkbook} {
		var log []string
		a := fakeExcel{t, "Excel", &log, false}
		dir := t.TempDir()
		pdf, err := printExcel(context.Background(), a, dir, "book.xls", m)
		check(t, err)
		d, err := parsePDF("example.xls", pdf)
		check(t, err)
		if (m == fitPage && d.PDF.NumPages() != 1) || (m != fitPage && d.PDF.NumPages() != 3) {
			t.Fatal("incorrect page count")
		}
		want := []string{"Excel.Visible[false]", "Excel.DisplayAlerts[false]", "Excel.EnableEvents[false]", "Excel.ScreenUpdating[false]", "Excel.Workbooks[]", "Excel.AutomationSecurity[3]", "Workbooks.Open[" + filepath.Join(dir, "book.xls") + " 0 true 1   true]"}
		if m != fromWorkbook {
			h := "false"
			if m == fitPage {
				h = "1"
			}
			want = append(want, "Open.Sheets[]", "Sheets.Count[]", "Sheets.Item[1]", "Sheet1.Visible[]", "Sheet1.PageSetup[]", "PageSetup.PaperSize[9]", "PageSetup.Zoom[false]", "PageSetup.FitToPagesWide[1]", "PageSetup.FitToPagesTall["+h+"]", "PageSetup.release[]", "Sheet1.release[]", "Sheets.Item[2]", "Sheet2.Visible[]", "Sheet2.release[]")
		}
		want = append(want, "Open.ExportAsFixedFormat[0 "+filepath.Join(dir, "print.pdf")+" 0 false false]")
		if m != fromWorkbook {
			want = append(want, "Sheets.release[]")
		}
		want = append(want, "Open.Close[false]", "Open.release[]", "Workbooks.release[]")
		if !reflect.DeepEqual(log, want) {
			t.Fatalf("mode %d got %q expected %q", m, log, want)
		}
		log = nil
		a.fail = true
		if _, err := printExcel(context.Background(), a, dir, "book.xls", m); err == nil || !reflect.DeepEqual(log, want) {
			t.Fatal("cleanup after export failure", log)
		}
	}
}

func TestExcelChoice(t *testing.T) {
	var staged string
	native := func(ctx context.Context, dir, name string, mode printMode) ([]byte, error) {
		staged = filepath.Join(dir, name)
		data, err := os.ReadFile(staged)
		check(t, err)
		if string(data) != "test data" || mode != fitPage {
			t.Fatal("wrong temporary input")
		}
		return samples.ReadFile("examples/invoice.pdf")
	}
	exe, err := os.Executable()
	check(t, err)
	for _, paths := range [][]string{nil, {exe}} {
		choice, err := selectOffice(native, paths, "")
		check(t, err)
		if choice.name() != "Microsoft Excel" {
			t.Fatal("Excel not selected")
		}
		src := filepath.Join(t.TempDir(), "Файл.XLS")
		check(t, os.WriteFile(src, []byte("test data"), 0600))
		doc, err := choice.convert(context.Background(), src, fitPage)
		check(t, err)
		if doc.Path != src || src == staged || !doc.canExport() {
			t.Fatal("invalid source handling")
		}
		if _, err := os.Stat(staged); !os.IsNotExist(err) {
			t.Fatal("temporary file retained")
		}
	}
	b := newBench(t, 1)
	b.importing = &workbookImport{path: "Счёт.xlsx", office: officeChoice{native: native, calc: exe, engine: msExcel}}
	b.frame()
	b.click(675, 298)
	if b.importing.office.engine != libreCalc {
		t.Fatal("manual switch to Calc")
	}
	b.click(842, 298)
	if b.importing.office.engine != builtIn {
		t.Fatal("manual switch to Go")
	}
	b.click(490, 298)
	if b.importing.office.engine != msExcel {
		t.Fatal("manual switch to Excel")
	}
	only, err := selectOffice(nil, nil, "")
	check(t, err)
	if only.engine != builtIn {
		t.Fatal("missing built-in fallback")
	}
	forced, err := selectOffice(native, nil, exe)
	check(t, err)
	if forced.engine != libreCalc {
		t.Fatal("explicit override")
	}
}
