package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type printMode int

const (
	fitWidth printMode = iota
	fitPage
	fromWorkbook
)

func isWorkbook(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xls", ".xlsx":
		return true
	}
	return false
}

type nativeConverter func(ctx context.Context, dir, name string, mode printMode) ([]byte, error)
type converter uint8

const (
	builtIn converter = iota
	msExcel
	libreCalc
)

func (e converter) name() string {
	switch e {
	case msExcel:
		return "Microsoft Excel"
	case libreCalc:
		return "LibreOffice Calc"
	default:
		return "Встроенный (Go)"
	}
}

type officeChoice struct {
	native nativeConverter
	calc   string
	engine converter
}

func (o officeChoice) name() string {
	return o.engine.name()
}

func (o officeChoice) available() []converter {
	var list []converter
	if o.native != nil {
		list = append(list, msExcel)
	}
	if o.calc != "" {
		list = append(list, libreCalc)
	}
	return append(list, builtIn)
}
func findOffice() (officeChoice, error) {
	return selectOffice(excelConverter(), officePaths(), os.Getenv("PDFSTAMP_SOFFICE"))
}
func selectOffice(native nativeConverter, paths []string, override string) (officeChoice, error) {
	choice := officeChoice{native: native}
	if override != "" {
		paths = []string{override}
	}
	for _, p := range paths {
		if exe, e := exec.LookPath(p); e == nil && filepath.IsAbs(exe) {
			choice.calc = exe
			break
		}
	}
	if override != "" && choice.calc == "" {
		return officeChoice{}, errors.New("проверьте путь к LibreOffice в PDFSTAMP_SOFFICE")
	}
	choice.engine = choice.available()[0]
	if override != "" {
		choice.engine = libreCalc
	}
	return choice, nil
}

func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if strings.HasPrefix(p, "//") {
		return "file:" + (&url.URL{Path: p}).EscapedPath()
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// Use a separate profile for every conversion. A running desktop instance
// must never receive a command or open the workbook in the user's profile.
const officeSettings = `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry">
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item>
<item oor:path="/org.openoffice.Office.Calc/Content/Update"><prop oor:name="Link" oor:op="fuse"><value>2</value></prop></item>
</oor:items>`

func convertWorkbook(parent context.Context, path string, mode printMode) (*Document, error) {
	choice, err := findOffice()
	if err != nil {
		return nil, err
	}
	return choice.convert(parent, path, mode)
}

func (o officeChoice) convert(parent context.Context, path string, mode printMode) (*Document, error) {
	if !isWorkbook(path) || mode < fitWidth || mode > fromWorkbook {
		return nil, errors.New("ожидался файл XLS или XLSX")
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	data, err := readLimit(path, 64<<20)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	if o.engine == builtIn {
		return convertGo(ctx, path, data, mode)
	}
	tmp, err := os.MkdirTemp("", "pdfstamp-excel-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		// A virus scanner or a terminating office process may briefly hold a file.
		for i := 0; i < 12; i++ {
			if os.RemoveAll(tmp) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	name := "book" + strings.ToLower(filepath.Ext(path))
	if o.engine == msExcel {
		if name == "book.xlsx" {
			if _, err = prepareWorkbook(ctx, data, fromWorkbook); err != nil {
				return nil, fmt.Errorf("не удалось прочитать XLSX: %w", err)
			}
		}
		if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return nil, err
		}
		pdf, err := o.native(ctx, tmp, name, mode)
		if ctx.Err() == context.DeadlineExceeded {
			return nil, errors.New("Microsoft Excel не завершил импорт за две минуты")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, fmt.Errorf("Microsoft Excel: %w. Попробуйте другой конвертер в окне импорта", err)
		}
		d, err := parsePDF(path, pdf)
		if err == nil && mode == fitWidth {
			return trimOverflow(ctx, d)
		}
		return d, err
	}
	return convertCalc(ctx, tmp, path, name, o.calc, data, mode)
}

func convertCalc(ctx context.Context, tmp, path, name, exe string, data []byte, mode printMode) (*Document, error) {
	profile, err := filepath.Abs(filepath.Join(tmp, "profile"))
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Join(profile, "user"), 0700); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(profile, "user", "registrymodifications.xcu"), []byte(officeSettings), 0600); err != nil {
		return nil, err
	}
	stage := func(source, format, out string, limit int64) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cmd := exec.Command(exe, "-env:UserInstallation="+fileURL(profile), "--headless", "--nologo", "--nodefault", "--norestore", "--convert-to", format, "--outdir", ".", source)
		cmd.Dir = tmp
		cmd.Env = append(os.Environ(), "TEMP="+tmp, "TMP="+tmp, "TMPDIR="+tmp)
		err := runOffice(ctx, cmd)
		if ctx.Err() == context.DeadlineExceeded {
			return nil, errors.New("импорт Excel превысил 2 минуты. Уменьшите область печати в книге")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, fmt.Errorf("ошибка запуска LibreOffice Calc: %w", err)
		}
		dest := filepath.Join(tmp, out)
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			return nil, errors.New("LibreOffice не создал файл. Проверьте формат книги, пароль и область печати")
		}
		return readLimit(dest, limit)
	}
	if name == "book.xls" && mode != fromWorkbook {
		if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return nil, err
		}
		name = "book.xlsx"
		data, err = stage("book.xls", "xlsx:Calc MS Excel 2007 XML", name, 64<<20)
		if err != nil {
			return nil, err
		}
	}
	if name == "book.xlsx" {
		data, err = prepareWorkbook(ctx, data, mode)
		if err != nil {
			return nil, fmt.Errorf("не удалось подготовить XLSX. Проверьте файл и защиту паролем: %w", err)
		}
	}
	if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
		return nil, err
	}
	pdf, err := stage(name, "pdf:calc_pdf_Export", "book.pdf", 256<<20)
	if err != nil {
		return nil, err
	}
	// Cera retains the PDF bytes. Only the original filename survives outside
	// the temporary directory, for the window title and the suggested Save As.
	d, err := parsePDF(path, pdf)
	if err == nil && mode == fitWidth {
		return trimOverflow(ctx, d)
	}
	if err == nil && mode == fitPage {
		return onePagePerSheet(ctx, d)
	}
	return d, err
}
