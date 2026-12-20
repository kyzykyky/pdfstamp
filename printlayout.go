package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Only worksheet parts need different page settings. Preserve relationships,
// styles, drawings, formulas, defined print areas and hidden-sheet flags.
func prepareWorkbook(ctx context.Context, src []byte, mode printMode) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil {
		return nil, err
	}
	var total uint64
	if len(r.File) > 12000 {
		return nil, errors.New("слишком много частей в XLSX")
	}
	for _, part := range r.File {
		if part.UncompressedSize64 > 512<<20-total {
			return nil, errors.New("распакованный XLSX превышает 512 МиБ")
		}
		total += part.UncompressedSize64
	}
	if mode == fromWorkbook {
		return src, nil
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	count := 0
	for _, part := range r.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := strings.ToLower(part.Name)
		if path.Dir(name) != "xl/worksheets" || path.Ext(name) != ".xml" {
			if err = w.Copy(part); err != nil {
				return nil, err
			}
			continue
		}
		if part.UncompressedSize64 > 128<<20 {
			return nil, errors.New("лист больше 128 МиБ. Попробуйте режим «Как в книге»")
		}
		f, err := part.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(io.LimitReader(f, 128<<20+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		data, err := pageLayout(ctx, content, mode)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part.Name, err)
		}
		dest, err := w.Create(part.Name)
		if err != nil {
			return nil, err
		}
		if _, err = dest.Write(data); err != nil {
			return nil, err
		}
		count++
	}
	if count == 0 {
		return nil, errors.New("нет обычных листов. Попробуйте режим «Как в книге»")
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Retain the original XML byte-for-byte outside the affected elements.
// RawToken keeps namespace prefixes (including extension namespaces).
func pageLayout(ctx context.Context, data []byte, mode printMode) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	var stack []xml.Name
	var pre string
	var copied, replaceDepth int
	var root, props, fit, setup bool
	end := func() int { return int(dec.InputOffset()) }
	insert := func(at int, content string) {
		out.Write(data[copied:at])
		out.WriteString(content)
		copied = at
	}
	fitTag := func() string { return "<" + pre + `pageSetUpPr fitToPage="1"/>` }
	setupTag := func(attrs []xml.Attr) string {
		h := 0
		if mode == fitPage {
			h = 1
		}
		var extra bytes.Buffer
		for _, a := range attrs {
			switch a.Name.Local {
			case "orientation", "blackAndWhite", "draft", "cellComments", "errors", "firstPageNumber", "useFirstPageNumber":
				extra.WriteString(" " + a.Name.Local + "=\"")
				xml.EscapeText(&extra, []byte(a.Value))
				extra.WriteByte('"')
			}
		}
		return fmt.Sprintf(`<%spageSetup paperSize="9" fitToWidth="1" fitToHeight="%d"%s/>`, pre, h, extra.String())
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := end()
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		depth := len(stack)
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || t.Name.Local != "worksheet" {
					return nil, errors.New("неизвестный тип листа")
				}
				if t.Name.Space != "" {
					pre = t.Name.Space + ":"
				}
				root = true
			}
			if depth == 1 {
				if !props && t.Name.Local != "sheetPr" {
					insert(start, "<"+pre+"sheetPr>"+fitTag()+"</"+pre+"sheetPr>")
					props = true
				}
				switch t.Name.Local {
				case "sheetPr":
					props = true
					if bytes.HasSuffix(data[start:end()], []byte("/>")) {
						insert(end()-2, ">"+fitTag()+"</"+pre+"sheetPr>")
						copied = end()
						fit = true
					}
				case "pageSetup":
					insert(start, setupTag(t.Attr))
					replaceDepth = depth + 1
					setup = true
				case "rowBreaks", "colBreaks":
					// Manual breaks conflict with the user's explicit fit-to-page request.
					insert(start, "")
					replaceDepth = depth + 1
				case "headerFooter", "customProperties", "cellWatches", "ignoredErrors", "smartTags", "drawing", "legacyDrawing", "legacyDrawingHF", "picture", "oleObjects", "controls", "webPublishItems", "tableParts", "extLst":
					if !setup {
						insert(start, setupTag(nil))
						setup = true
					}
				}
			}
			if depth == 2 && stack[1].Local == "sheetPr" && t.Name.Local == "pageSetUpPr" {
				insert(start, fitTag())
				replaceDepth = depth + 1
				fit = true
			}
			stack = append(stack, t.Name)
		case xml.EndElement:
			if depth == 0 || stack[depth-1] != t.Name {
				return nil, errors.New("ошибка структуры XML")
			}
			stack = stack[:depth-1]
			if depth == replaceDepth {
				copied = end()
				replaceDepth = 0
			}
			if depth == 2 && t.Name.Local == "sheetPr" && !fit {
				insert(start, fitTag())
				fit = true
			}
			if depth == 1 && !setup {
				insert(start, setupTag(nil))
				setup = true
			}
		}
	}
	if !root || len(stack) != 0 || !setup || !props {
		return nil, errors.New("лист не содержит данных")
	}
	out.Write(data[copied:])
	return out.Bytes(), nil
}
