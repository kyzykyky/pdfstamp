package main

import (
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
)

func pressed(s surface, name key.Name, mods key.Modifiers) bool {
	for {
		e, ok := s.Event(key.Filter{Name: name, Required: mods})
		if !ok {
			return false
		}
		if e.(key.Event).State == key.Press {
			return true
		}
	}
}

func (p *photoEditor) keys(s surface) bool {
	u := s.ui
	if pressed(s, key.NameEscape, 0) {
		if p.drag {
			p.cancelDrag()
			p.history.pending = nil
			u.wake()
			return false
		} else {
			u.edit = nil
		}
		u.wake()
		return true
	}
	busy := p.drag || p.history.pending != nil
	if pressed(s, "S", key.ModShortcut) && !busy {
		u.after = func() { p.save(u, false) }
	}
	if u.doc != nil && (pressed(s, key.NameReturn, key.ModShortcut) || pressed(s, key.NameEnter, key.ModShortcut)) && !busy {
		u.after = func() { p.save(u, true) }
	}
	// Text editors own the clipboard and their own undo stack while focused.
	if s.Focused(&p.name) || s.Focused(&p.width) {
		return false
	}
	switch {
	case pressed(s, "Z", key.ModShortcut):
		p.undo(false)
	case pressed(s, "Y", key.ModShortcut), pressed(s, "Z", key.ModShortcut|key.ModShift):
		p.undo(true)
	case pressed(s, "C", 0) && !busy:
		p.eraseMode = false
	case pressed(s, "E", 0) && !busy:
		p.eraseMode = true
		p.showOrig = false
	}
	return false
}

func (s surface) historyButtons(id string, x float64, past, future bool, undo func(bool)) {
	if s.button(id+"undo", x, 14, 36, 36, "", iUndo, darkEnabled(past)) {
		undo(false)
	}
	if s.button(id+"redo", x+42, 14, 36, 36, "", iRedo, darkEnabled(future)) {
		undo(true)
	}
}

func (u *UI) shortcutButton(s surface, x float64) {
	if s.button("keyboard", x, 14, 36, 36, "", iKeyboard, inverse) {
		u.showKeys = true
		s.Execute(key.FocusCmd{})
	}
}

func modifierLabel() string {
	if key.ModShortcut == key.ModCommand {
		return "Cmd"
	}
	return "Ctrl"
}

// Draw each key as a separate keycap. Return the start of the following label.
func (s surface) keycaps(x, y float64, names ...string) float64 {
	for i, name := range names {
		if i > 0 {
			s.mid(x, y, 16, 22, 12, "+", muted, false)
			x += 16
		}
		w := max(24, 14+float64(utf8.RuneCountInString(name))*8)
		s.box(x, y+2, w, 21, 5, rgb(0xc5d0df))
		s.box(x, y, w, 21, 5, mild)
		s.border(x, y, w, 21, 5, edge)
		s.mid(x, y, w, 21, 12, name, ink, true)
		x += w
	}
	return x + 8
}

func (s surface) shortcutHints() {
	y := s.h - 27
	x := s.keycaps(16, y, tr.arrows)
	s.label(x, y, 65, 22, 12, tr.move, muted, false)
	x = s.keycaps(x+64, y, modifierLabel(), tr.wheel)
	s.label(x, y, 80, 22, 12, tr.zoom, muted, false)
	x = s.keycaps(x+80, y, "Del")
	s.label(x, y, 125, 22, 12, tr.removeFromPage, muted, false)
	x = s.keycaps(x+125, y, "F1")
	s.label(x, y, 155, 22, 12, tr.shortcuts, muted, false)
}

func (u *UI) shortcutPanel(s surface) {
	defer clip.Rect{Max: s.Constraints.Max}.Push(s.Ops).Pop()
	event.Op(s.Ops, &u.showKeys)
	pointer.CursorDefault.Add(s.Ops)
	s.box(0, 0, s.w, s.h, 0, col{R: 9, G: 23, B: 43, A: 170})
	x, y := (s.w-814)/2, (s.h-476)/2
	s.tourPanel(x, y, 814, 476)
	s.ico(x+24, y+22, 26, iKeyboard, blue)
	s.label(x+63, y+12, 580, 46, 21, tr.shortcuts, ink, true)
	if s.button("keysClose", x+758, y+16, 36, 36, "", iClose, light) || pressed(s, key.NameEscape, 0) || pressed(s, key.NameF1, 0) {
		u.showKeys = false
		u.wake()
	}
	s.box(x+24, y+66, 766, 1, 0, edge)
	mod := modifierLabel()
	column := func(left, offset float64, title string) func(string, ...string) {
		s.label(left, y+78+offset, 365, 30, 16, title, blue, true)
		top := y + 121 + offset
		return func(action string, keys ...string) {
			s.keycaps(left, top, keys...)
			s.label(left+186, top-3, 192, 28, 13, action, ink, false)
			top += 34
		}
	}
	pdf := column(x+24, 0, tr.documentKeys)
	pdf(tr.openFile, mod, "O")
	pdf(tr.savePDF, mod, "S")
	pdf(tr.savePage, mod, "Shift", "S")
	pdf(tr.cut, mod, "X")
	pdf(tr.copyItem, mod, "C")
	pdf(tr.clipHint, mod, "V")
	pdf(tr.duplicate, mod, "D")
	pdf(tr.removeFromPage, "Del")
	pdf(tr.move, tr.arrows)
	pdf(tr.zoom, mod, tr.wheel)
	edit := column(x+420, 0, tr.photoKeys)
	edit(tr.crop, "C")
	edit(tr.eraser, "E")
	edit(tr.saveToLibrary, mod, "S")
	edit(tr.saveAndInsert, mod, "Enter")
	common := column(x+420, 180, tr.bothEditors)
	common(tr.undo, mod, "Z")
	common(tr.redo, mod, "Shift", "Z")
	common(tr.redo, mod, "Y")
	common(tr.cancelDrag, "Esc")
}
