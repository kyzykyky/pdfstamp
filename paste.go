package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/op/paint"
)

const clipLimit = 64 << 20

type clipContent struct {
	path string
	data []byte
	dib  bool
	read func() (clipContent, error)
}
type pasteResult struct {
	path, name, info string
	photo            *image.NRGBA
	pic              paint.ImageOp
	err              error
}
type pastePreview struct {
	done   chan pasteResult
	cancel context.CancelFunc
	pasteResult
}

func (u *UI) paste() {
	if u.clipboard != nil && u.copiedAt == u.clipVersion() {
		if u.doc != nil {
			u.duplicate(*u.clipboard)
		}
		return
	}
	if u.clipReader == nil {
		return
	}
	content, err := u.clipReader()
	if !u.fail(err) {
		u.previewPaste(content)
	}
}

func (u *UI) previewPaste(content clipContent) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	ch := make(chan pasteResult, 1)
	u.pastePanel = &pastePreview{done: ch, cancel: cancel}
	go func() {
		defer cancel()
		r := pasteResult{path: content.path}
		r.err = r.prepare(ctx, content)
		ch <- r
		u.wake()
	}()
	u.wake()
}

func (r *pasteResult) prepare(ctx context.Context, c clipContent) error {
	if c.read != nil {
		data, err := c.read()
		if err != nil {
			return err
		}
		c = data
		r.path = c.path
	}
	path := r.path
	r.name = filepath.Base(path)
	var err error
	switch {
	case path == "":
		if len(c.data) == 0 {
			return errors.New(tr.clipEmpty)
		}
		if len(c.data) > clipLimit {
			return errors.New(tr.imageTooLarge)
		}
		r.name = tr.clipPhotoName
		if c.dib {
			r.photo, err = decodeDIB(c.data)
		} else {
			r.photo, err = decodeImage(c.data)
		}
	case allowedFile(path, strings.Fields(imageFormats)):
		r.photo, err = readImage(path)
	case allowedFile(path, strings.Fields(documentFormats)):
		var d *Document
		if isWorkbook(path) {
			r.info = tr.clipExcel
			data, e := readLimit(path, clipLimit)
			if e != nil {
				return e
			}
			d, err = convertGo(ctx, path, data, fitWidth)
			// An external Excel engine may still open a workbook unsupported by Go.
			if err != nil {
				r.info = tr.previewUnavailable
				return nil
			}
		} else {
			d, err = loadPDF(path)
			if err != nil {
				return err
			}
			r.info = fmt.Sprintf("PDF   ·   1 / %d", d.PDF.NumPages())
		}
		size, err := d.size(0)
		if err != nil {
			return err
		}
		im, err := d.render(0, min(1000/size.X, 620/size.Y))
		if err != nil {
			return err
		}
		r.pic = paint.NewImageOp(im)
		return nil
	default:
		return errors.New(tr.dropInvalid)
	}
	if err != nil {
		return err
	}
	r.info = fmt.Sprintf("%d × %d px", r.photo.Rect.Dx(), r.photo.Rect.Dy())
	r.pic = paint.NewImageOp(resize(r.photo, 960))
	return nil
}
func (p *pastePreview) layout(s surface) {
	u := s.ui
	select {
	case r := <-p.done:
		p.done = nil
		p.pasteResult = r
		if u.fail(r.err) {
			u.pastePanel = nil
			return
		}
	default:
	}
	defer s.shade(p).Pop()
	x, y := (s.w-586)/2, (s.h-466)/2
	s.tourPanel(x, y, 586, 466)
	title := tr.fromClipboard
	if p.done == nil {
		title = tr.askPasteFile
		if p.photo != nil {
			title = tr.askPasteImage
		}
	}
	s.label(x+24, y+14, 490, 38, 21, title, ink, true)
	closeBtn := s.button("pasteX", x+535, y+15, 34, 34, "", iClose, light)
	s.box(x+24, y+62, 538, 260, 10, mild)
	if p.done != nil {
		s.mid(x+24, y+174, 538, 36, 15, tr.clipLoading, muted, false)
	} else {
		if p.pic.Size().X > 0 {
			s.contain(p.pic, x+34, y+72, 518, 240)
		} else {
			s.ico(x+264, y+162, 58, iPDF, blue)
		}
		s.mid(x+24, y+332, 538, 26, 15, p.name, ink, true)
		s.mid(x+24, y+358, 538, 24, 13, p.info, muted, false)
	}
	action, ic := tr.clipFile, iOpen
	if p.photo != nil {
		action, ic = tr.clipImage, iPic
	}
	cancel := s.button("pasteCancel", x+199, y+402, 120, 40, tr.cancel, nil, light)
	ok := s.button("pasteConfirm", x+331, y+402, 231, 40, action, ic, enabled(primary, p.done == nil))
	if closeBtn || cancel || pressed(s, key.NameEscape, 0) {
		p.cancel()
		u.pastePanel = nil
		u.wake()
	} else if p.done == nil && (ok || pressed(s, key.NameReturn, 0) || pressed(s, key.NameEnter, 0)) {
		u.pastePanel = nil
		u.after = func() {
			if p.path != "" {
				u.lastDir = filepath.Dir(p.path)
			}
			if p.photo != nil {
				name := strings.TrimSuffix(p.name, filepath.Ext(p.name))
				u.edit = newPhoto(Asset{Name: name, Width: 40}, p.photo)
			} else {
				u.open(p.path)
			}
		}
	}
}
