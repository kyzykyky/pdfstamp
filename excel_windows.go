package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func excelConverter() nativeConverter {
	// Detection must not start Excel or change the registry.
	k, err := registry.OpenKey(registry.CLASSES_ROOT, `Excel.Application\CLSID`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	if id, _, err := k.GetStringValue(""); err == nil && strings.EqualFold(id, "{00024500-0000-0000-C000-000000000046}") {
		return runExcel
	}
	return nil
}

// All interface references, including returned property values, belong to
// the same COM apartment. Never attach to the user's open Excel instance.
func runExcel(ctx context.Context, dir, name string, mode printMode) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if e, ok := err.(*ole.OleError); !ok || e.Code() != 1 {
			return nil, err
		} // S_FALSE: already initialized
	}
	defer ole.CoUninitialize()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	started := time.Now()
	instance, err := oleutil.CreateObject("Excel.Application")
	if err != nil {
		return nil, fmt.Errorf("не удалось запустить Excel. Проверьте установку и активацию Office. %w", err)
	}
	defer instance.Release()
	disp, err := instance.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, err
	}
	app := comObject{disp}
	defer app.release()
	user, err := app.number("UserControl")
	if err != nil {
		return nil, err
	}
	if user != 0 {
		return nil, errors.New("не удалось создать отдельный экземпляр Excel")
	}
	proc, err := excelProcess(app, started)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(proc)
	// A modal Excel prompt can block COM. Only cancel this private process
	// if Close and Quit have not completed within the grace period.
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-done:
			return
		case <-ctx.Done():
		}
		select {
		case <-done:
			return
		case <-time.After(1500 * time.Millisecond):
		}
		windows.TerminateProcess(proc, 1)
	}()
	defer func() { close(done); <-finished }()
	defer app.call("Quit")
	return printExcel(ctx, app, dir, name, mode)
}

// An Excel dialog can block a COM call. Keep a handle to this freshly
// launched, non-interactive server only, never a process selected by name.
func excelProcess(app comObject, started time.Time) (windows.Handle, error) {
	hwnd, err := app.number("Hwnd")
	if err != nil {
		return 0, err
	}
	var pid uint32
	if _, err = windows.GetWindowThreadProcessId(windows.HWND(uint32(hwnd)), &pid); err != nil {
		return 0, err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return 0, err
	}
	var created, exit, kernel, cpu windows.Filetime
	if err = windows.GetProcessTimes(proc, &created, &exit, &kernel, &cpu); err != nil || created.Nanoseconds() < started.UnixNano() {
		windows.CloseHandle(proc)
		return 0, errors.New("не удалось подтвердить запуск отдельного процесса Excel")
	}
	var path [windows.MAX_PATH]uint16
	size := uint32(len(path))
	if err = windows.QueryFullProcessImageName(proc, 0, &path[0], &size); err != nil || !strings.EqualFold(filepath.Base(windows.UTF16ToString(path[:])), "excel.exe") {
		windows.CloseHandle(proc)
		return 0, errors.New("не удалось определить экземпляр Excel")
	}
	return proc, nil
}

type automation interface {
	child(string, ...any) (automation, error)
	number(string) (int, error)
	set(string, any) error
	call(string, ...any) error
	release()
}
type comObject struct{ d *ole.IDispatch }

func (c comObject) release() { c.d.Release() }
func (c comObject) invoke(name string, kind int16, args ...any) (*ole.VARIANT, error) {
	v, err := c.d.InvokeWithOptionalArgs(name, kind, args)
	if err != nil {
		if v != nil {
			v.Clear()
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}
func (c comObject) child(name string, args ...any) (automation, error) {
	kind := int16(ole.DISPATCH_PROPERTYGET)
	if name == "Open" {
		kind = ole.DISPATCH_METHOD
	}
	v, err := c.invoke(name, kind, args...)
	if err != nil {
		return nil, err
	}
	if d := v.ToIDispatch(); d != nil {
		return comObject{d}, nil
	} // transfer reference to child
	v.Clear()
	return nil, fmt.Errorf("Excel не вернул объект %s", name)
}
func (c comObject) number(name string) (int, error) {
	v, err := c.invoke(name, ole.DISPATCH_PROPERTYGET)
	if err != nil {
		return 0, err
	}
	defer v.Clear()
	switch v.VT {
	case ole.VT_BOOL, ole.VT_I4, ole.VT_INT, ole.VT_I2, ole.VT_UI4, ole.VT_I8:
		return int(v.Val), nil
	}
	return 0, fmt.Errorf("неизвестный формат свойства %s", name)
}
func (c comObject) set(name string, arg any) error {
	v, err := c.invoke(name, ole.DISPATCH_PROPERTYPUT, arg)
	if v != nil {
		v.Clear()
	}
	return err
}
func (c comObject) call(name string, args ...any) error {
	v, err := c.invoke(name, ole.DISPATCH_METHOD, args...)
	if v != nil {
		v.Clear()
	}
	return err
}

func printExcel(ctx context.Context, app automation, dir, name string, mode printMode) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, key := range []string{"Visible", "DisplayAlerts", "EnableEvents", "ScreenUpdating"} {
		if err := app.set(key, false); err != nil {
			return nil, err
		}
	}
	books, err := app.child("Workbooks")
	if err != nil {
		return nil, err
	}
	defer books.release()
	// msoAutomationSecurityForceDisable. Do not update external workbook links
	// or write back, prompt for passwords, or add entries to Recent Files.
	if err = app.set("AutomationSecurity", 3); err != nil {
		return nil, err
	}
	book, err := books.child("Open", filepath.Join(dir, name), 0, true, 1, "", "", true)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть книгу. Проверьте формат и пароль. %w", err)
	}
	defer book.release()
	defer book.call("Close", false)
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if mode == fromWorkbook {
		return excelPDF(book, dir)
	}
	sheets, err := book.child("Sheets")
	if err != nil {
		return nil, err
	}
	defer sheets.release()
	count, err := sheets.number("Count")
	if err != nil {
		return nil, err
	}
	var visible []int
	for i := 1; i <= count; i++ {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		sheet, err := sheets.child("Item", i)
		if err != nil {
			return nil, err
		}
		ok, err := setExcelPage(sheet, mode)
		sheet.release()
		if err != nil {
			return nil, fmt.Errorf("лист %d. Проверьте доступность формата A4 или выберите «Как в книге». %w", i, err)
		}
		if ok {
			visible = append(visible, i)
		}
	}
	if len(visible) == 0 {
		return nil, errors.New("нет видимых листов для печати")
	}
	pdf, err := excelPDF(book, dir)
	if err != nil || mode != fitPage {
		return pdf, err
	}
	doc, err := parsePDF(name, pdf)
	if err != nil {
		return nil, err
	}
	if doc.PDF.NumPages() <= len(visible) {
		return pdf, nil
	}
	// Disjoint print areas or a minimum zoom can still split the sheet.
	// Excel's PDF bookmarks are not a reliable source of sheet boundaries.
	starts := []int{0}
	pages := 0
	for _, i := range visible[:len(visible)-1] {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		sheet, err := sheets.child("Item", i)
		if err != nil {
			return nil, err
		}
		part, err := excelPDF(sheet, dir)
		sheet.release()
		if err != nil {
			return nil, err
		}
		sub, err := parsePDF(name, part)
		if err != nil {
			return nil, err
		}
		pages += sub.PDF.NumPages()
		if pages >= doc.PDF.NumPages() {
			return nil, errors.New("не удалось определить границы листов. Выберите «По ширине A4»")
		}
		starts = append(starts, pages)
	}
	joined, err := assembleSheets(ctx, doc, starts)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err = joined.PDF.Edit().Save(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func excelPDF(obj automation, dir string) ([]byte, error) {
	path := filepath.Join(dir, "print.pdf")
	defer os.Remove(path)
	// xlTypePDF, xlQualityStandard, no document properties, respect print areas.
	if err := obj.call("ExportAsFixedFormat", 0, path, 0, false, false); err != nil {
		return nil, fmt.Errorf("не удалось создать PDF. %w", err)
	}
	return readLimit(path, 256<<20)
}

func setExcelPage(sheet automation, mode printMode) (bool, error) {
	visible, err := sheet.number("Visible")
	if err != nil || int32(visible) != -1 {
		return false, err
	}
	page, err := sheet.child("PageSetup")
	if err != nil {
		return false, err
	}
	defer page.release()
	if err = page.set("PaperSize", 9); err != nil {
		return false, err
	} // xlPaperA4
	if err = page.set("Zoom", false); err != nil {
		return false, err
	}
	if err = page.set("FitToPagesWide", 1); err != nil {
		return false, err
	}
	if mode == fitPage {
		return true, page.set("FitToPagesTall", 1)
	}
	return true, page.set("FitToPagesTall", false)
}
