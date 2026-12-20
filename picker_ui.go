package main

import (
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"strconv"
)

func (p *filePicker) layout(s surface) {
	u := s.ui
	select {
	case result := <-p.loading:
		p.loaded(u, result)
		if u.prompt != nil {
			return
		}
	default:
	}
	defer s.shade(p).Pop()
	enter := pressed(s, key.NameReturn, 0) || pressed(s, key.NameEnter, 0)
	x, y := (s.w-850)/2, (s.h-554)/2
	s.tourPanel(x, y, 850, 554)
	s.label(x+24, y+12, 600, 40, 20, p.title, ink, true)
	if s.button("fileX", x+790, y+14, 36, 34, "", iClose, light) {
		u.picker = nil
		return
	}
	s.box(x+22, y+62, 178, 376, 10, mild)
	g, t := s.at(x+28, y+70, 166, 360)
	material.List(u.theme, &p.links).Layout(g.ctx, len(p.places), func(gtx ctx, i int) layout.Dimensions {
		z := g
		z.ctx = gtx
		v := p.places[i]
		style := ghost
		if v.path == p.dir {
			style = chosen
		}
		if z.button("place"+strconv.Itoa(i), 0, 0, 154, 36, v.name, nil, style) {
			p.browse(u, v.path)
		}
		return layout.Dimensions{Size: z.pt(154, 40)}
	})
	t.Pop()
	if s.button("fileParent", x+216, y+62, 36, 36, "", iPrev, light) {
		p.browse(u, p.resolve(".."))
	}
	s.input(x+260, y+62, 428, 36, &p.address, tr.folderPath, false)
	goPath := s.button("fileGo", x+696, y+62, 82, 36, tr.goPath, nil, light)
	if s.button("fileNew", x+786, y+62, 40, 36, "", iNewFolder, enabled(light, p.loading == nil)) {
		p.creating = true
		p.folder.SetText("")
		s.Execute(key.FocusCmd{Tag: &p.folder})
	}
	s.border(x+216, y+110, 610, 328, 10, edge)
	if p.loading != nil || len(p.entries) == 0 {
		msg := tr.emptyFolder
		if p.loading != nil {
			msg = tr.readingDir
		}
		s.mid(x+216, y+245, 610, 38, 14, msg, muted, false)
	} else {
		g, t = s.at(x+222, y+116, 598, 316)
		material.List(u.theme, &p.list).Layout(g.ctx, len(p.entries), func(gtx ctx, i int) layout.Dimensions {
			z := g
			z.ctx = gtx
			e := p.entries[i]
			for {
				click, ok := e.click.Update(gtx)
				if !ok {
					break
				}
				if e.dir {
					p.browse(u, p.resolve(e.name))
				} else {
					p.creating = false
					p.name.SetText(e.name)
					if click.NumClicks == 2 && p.ext == "" {
						u.after = func() { p.submit(u, false) }
					}
				}
				u.wake()
			}
			return e.click.Layout(gtx, func(gtx ctx) layout.Dimensions {
				z.ctx = gtx
				pointer.CursorPointer.Add(z.Ops)
				w := float64(gtx.Constraints.Max.X) / s.dp
				if p.name.Text() == e.name && !e.dir {
					z.box(0, 0, w, 34, 6, tint)
				} else if e.click.Hovered() {
					z.box(0, 0, w, 34, 6, mild)
				}
				ic, c := iPDF, muted
				if e.dir {
					ic, c = iOpen, blue
				}
				z.ico(10, 8, 18, ic, c)
				z.label(38, 0, w-48, 34, 14, e.name, ink, false)
				return layout.Dimensions{Size: z.pt(w, 35)}
			})
		})
		t.Pop()
	}
	label, ed, action := tr.fileName, &p.name, tr.openFile
	if p.ext != "" {
		action = tr.saveFile
	}
	if p.creating {
		label, ed, action = tr.folderName, &p.folder, tr.makeFolder
	}
	s.label(x+24, y+450, 184, 36, 14, label, muted, true)
	s.input(x+216, y+450, 610, 36, ed, label, false)
	s.label(x+24, y+498, 480, 36, 13, p.formatLabel(), muted, false)
	cancel := s.button("fileCancel", x+532, y+498, 122, 36, tr.cancel, nil, light)
	ok := s.button("fileAccept", x+666, y+498, 160, 36, action, nil, enabled(primary, p.loading == nil))

	if cancel || pressed(s, key.NameEscape, 0) {
		if p.creating {
			p.creating = false
		} else {
			u.picker = nil
		}
		u.wake()
	} else if goPath || (enter && s.Focused(&p.address)) {
		p.creating = false
		u.after = func() { p.submit(u, true) }
	} else if (ok || enter) && p.loading == nil {
		u.after = func() { p.submit(u, false) }
	}
}
