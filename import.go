package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"gioui.org/io/key"
	"gioui.org/op"
)

type workbookResult struct {
	doc *Document
	err error
}

type workbookImport struct {
	path     string
	office   officeChoice
	mode     printMode
	cancel   context.CancelFunc
	done     chan workbookResult
	stopping bool
}

func (u *UI) startImport(job *workbookImport) {
	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	job.done = make(chan workbookResult, 1)
	go func() {
		defer cancel()
		doc, err := job.office.convert(ctx, job.path, job.mode)
		job.done <- workbookResult{doc, err}
		u.wake()
	}()
	u.wake()
}

func (u *UI) stopImport() {
	if job := u.importing; job != nil && job.done != nil {
		job.cancel()
		<-job.done
	}
	u.importing = nil
}

func (u *UI) importPanel(s surface) {
	job := u.importing
	x, y := s.w/2-334, s.h/2-220
	s.box(x, y, 668, 440, 18, white)
	s.box(x+28, y+26, 42, 42, 11, tint)
	s.ico(x+37, y+35, 24, iPDF, blue)
	s.label(x+86, y+18, 322, 32, 21, "Импорт Excel", ink, true)
	if job.done != nil {
		s.mid(x+433, y+17, 207, 34, 14, job.office.name(), muted, true)
	}
	s.label(x+86, y+50, 540, 24, 14, filepath.Base(job.path), muted, false)
	s.box(x+28, y+92, 612, 1, 0, edge)
	var back, enter bool
	for {
		ev, ok := s.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameReturn})
		if !ok {
			break
		}
		if e := ev.(key.Event); e.State == key.Press {
			back = back || e.Name == key.NameEscape
			enter = enter || e.Name == key.NameReturn
		}
	}
	if job.done != nil {
		select {
		case res := <-job.done:
			u.importing = nil
			if !job.stopping && res.err == nil {
				u.setDoc(res.doc)
				u.notice(fmt.Sprintf("%s   ·   Страниц в PDF — %d. Проверьте разметку перед сохранением.", job.office.name(), res.doc.PDF.NumPages()))
			} else if !job.stopping && !errors.Is(res.err, context.Canceled) {
				u.after = func() { u.fail(res.err) }
			}
			u.wake()
			return
		default:
		}
		title := job.office.name() + "   ·   Подготовка PDF…"
		if job.stopping {
			title = "Удаление временных файлов…"
		}
		s.mid(x+28, y+146, 612, 38, 20, title, ink, true)
		s.mid(x+28, y+190, 612, 32, 14, "Исходная книга останется без изменений.", muted, false)
		s.box(x+154, y+256, 360, 5, 2, mild)
		s.box(x+154+float64(s.Now.UnixMilli()%1500)*.19, y+256, 75, 5, 2, blue)
		s.Execute(op.InvalidateCmd{At: s.Now.Add(50 * time.Millisecond)})
		if s.button("cancelExcel", x+254, y+354, 160, 42, "Отмена", nil, enabled(light, !job.stopping)) || back {
			job.stopping = true
			job.cancel()
		}
		return
	}
	engines := job.office.available()
	s.label(x+28, y+101, 110, 34, 14, "Конвертер", ink, true)
	width := min(190.0, 504/float64(len(engines))-6)
	for i, e := range engines {
		style := light
		if e == job.office.engine {
			style = chosen
		}
		if s.button(fmt.Sprint("engine", e), x+142+float64(i)*(width+6), y+101, width, 34, e.name(), nil, style) {
			job.office.engine = e
			u.wake()
		}
	}
	if len(engines) == 1 {
		s.label(x+350, y+101, 290, 34, 13, "Работает без офисных программ", muted, false)
	}
	options := []struct{ title, line1, line2 string }{
		{"По ширине A4", "Все столбцы поместятся по ширине.", "Длинная таблица продолжится на следующих страницах."},
		{"Один лист на A4", "Каждый лист уменьшается до одной страницы.", "При большом числе строк текст может стать мелким."},
		{"Как в книге", "Сохранить формат бумаги, масштаб и разрывы", "из параметров печати Excel."},
	}
	if job.office.engine == builtIn {
		options[2].line1 = "Учитывать основные настройки печати."
		options[2].line2 = "Разметка может отличаться от Excel."
	}
	for i, opt := range options {
		top := y + 148 + float64(i)*66
		style := light
		if job.mode == printMode(i) {
			style = chosen
		}
		if s.button(fmt.Sprint("printMode", i), x+28, top, 185, 48, opt.title, nil, style) {
			job.mode = printMode(i)
		}
		s.label(x+232, top, 408, 24, 13, opt.line1, ink, false)
		s.label(x+232, top+23, 408, 23, 13, opt.line2, muted, false)
	}
	s.box(x+28, y+354, 612, 1, 0, edge)
	if job.office.engine == builtIn {
		s.label(x+28, y+371, 310, 23, 13, "Проверьте суммы и разметку.", ink, true)
		s.label(x+28, y+393, 310, 23, 13, "Рисунки и диаграммы не переносятся.", muted, false)
	} else {
		s.label(x+28, y+374, 294, 42, 13, "Все страницы войдут в один PDF.", green, false)
	}
	if s.button("backExcel", x+342, y+374, 110, 42, "Отмена", nil, light) || back {
		u.importing = nil
		u.wake()
		return
	}
	if s.button("importExcel", x+464, y+374, 176, 42, "Открыть как PDF", iOpen, primary) || enter {
		u.startImport(job)
	}
}
