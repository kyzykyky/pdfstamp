package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed examples/invoice.pdf examples/stamp.jpg examples/signature.jpg
var samples embed.FS

type UI struct {
	win           *app.Window
	config        app.Config
	drops         chan string
	detachDrop    func()
	mousePosition func() (image.Point, bool)
	theme         *material.Theme
	lib           *Library
	buttons       map[string]*widget.Clickable
	rows          map[string]*row
	assets        []Asset
	search        widget.Editor
	list          widget.List
	order         int
	edit          *photoEditor
	importing     *workbookImport
	view          viewport
	doc           *Document
	pics          map[*image.NRGBA]paint.ImageOp
	clipboard     *Placement
	dragAsset     *Asset
	dragPoint     point
	status        string
	expires       time.Time
	after         func()
	props         properties
	tour          *tutorial
	showKeys      bool
	closing       closeState
	prompt        *promptPanel
	picker        *filePicker
	lastDir       string
	startupErr    error
	tempDir       string
	spot          *tourSpot // only set on the read-only tutorial scene
}

func smoke() bool { return len(os.Args) == 2 && os.Args[1] == "--smoke-test" }
func main() {
	go func() {
		if err := run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}
func newUI() *UI {
	u := &UI{theme: material.NewTheme(), buttons: make(map[string]*widget.Clickable)}
	u.list.Axis = layout.Vertical
	u.theme.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	u.theme.ContrastBg = blue
	u.theme.Fg = ink
	return u
}

func (u *UI) initLibrary() error {
	path, e := storagePath()
	if e != nil {
		return e
	}
	if smoke() {
		path, e = os.MkdirTemp("", "pdfstamp-check-*")
		if e != nil {
			return e
		}
		u.tempDir = path
	}
	lib, e := openLibrary(path)
	if e != nil {
		return fmt.Errorf(tr.libraryUnavailable, path, e)
	}
	u.lib = lib
	return u.reload()
}
func run() error {
	u := newUI()
	u.win = new(app.Window)
	u.drops = make(chan string, 8)
	defer u.stopDrops()
	u.startupErr = u.initLibrary()
	defer func() {
		if u.lib != nil {
			u.lib.db.Close()
		}
		if u.tempDir != "" {
			os.Remove(filepath.Join(u.tempDir, "library.db"))
			os.Remove(u.tempDir)
		}
	}()
	if smoke() && u.startupErr != nil {
		return u.startupErr
	}
	u.win.Option(app.Title("PDF Stamp"), app.Size(1240, 800), app.MinSize(970, 654), app.Decorated(false), app.Maximized.Option())
	defer u.stopImport()
	if u.startupErr == nil && len(os.Args) > 1 {
		if os.Args[1] == "--demo" || smoke() {
			u.demo()
		} else if !strings.HasPrefix(os.Args[1], "-") {
			u.receiveFile(os.Args[1])
		}
	}
	if u.startupErr == nil && len(os.Args) < 2 {
		if dir, err := os.UserConfigDir(); err == nil {
			u.offerTour(filepath.Join(dir, "PDFStamp"))
		}
	}
	var ops op.Ops
	frames := 0
	for {
		ev := u.win.Event()
		u.trackWindow(ev)
		switch ev := ev.(type) {
		case app.ConfigEvent:
			u.config = ev.Config
		case app.DestroyEvent:
			return ev.Err
		case *app.ClosingEvent:
			if u.requestClose() {
				ev.Abort()
				u.wake()
			}
		case app.FrameEvent:
			g := app.NewContext(&ops, ev)
			k := float64(g.Metric.PxPerDp)
			s := surface{ctx: g, ui: u, dp: k, w: float64(g.Constraints.Max.X) / k, h: float64(g.Constraints.Max.Y) / k, offset: image.Pt(ev.Metric.Dp(ev.Insets.Left), ev.Metric.Dp(ev.Insets.Top))}
			u.windowFrame(s)
			ev.Frame(g.Ops)
			if smoke() {
				frames++
				if u.doc == nil || u.view.paper.Size().X < 1 || len(u.doc.Items) != 2 {
					return errors.New(tr.demoFailed)
				}
				if frames >= 2 {
					u.win.Perform(system.ActionClose)
				} else {
					u.wake()
				}
			}
			if u.after != nil {
				fn := u.after
				u.after = nil
				fn()
				u.wake()
			}
		}
	}
}
func (u *UI) wake() {
	if u.win != nil {
		u.win.Invalidate()
	}
}
func (u *UI) notice(msg string) {
	u.status = msg
	u.expires = time.Now().Add(5 * time.Second)
	u.wake()
}
func (u *UI) fail(err error) bool {
	if err == nil {
		return false
	}
	u.message(tr.errorTitle, err.Error())
	return true
}
func number(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
}
func (u *UI) reload() error {
	a, e := u.lib.list()
	if e != nil {
		return e
	}
	u.assets = a
	u.rows = map[string]*row{}
	for _, v := range a {
		im, e := png.Decode(bytes.NewReader(v.Thumb))
		if e != nil {
			return e
		}
		u.rows[v.ID] = &row{thumb: paint.NewImageOp(im)}
	}
	u.list.Position = layout.Position{}
	return nil
}
func (u *UI) setDoc(d *Document) {
	u.doc = d
	u.view = viewport{page: -1, zoom: 1}
	u.props = properties{}
	u.pics = map[*image.NRGBA]paint.ImageOp{}
	u.status = ""
	if u.win != nil {
		u.win.Option(app.Title("PDF Stamp   /   " + filepath.Base(d.Path)))
	}
}
func (u *UI) open(path string) {
	if path == "" {
		u.pick(tr.openDocument, documentFormats, "", u.open)
		return
	}
	if u.doc.dirty() {
		u.ask(tr.confirmOpen, tr.openFile, func() { u.loadDocument(path) })
		return
	}
	u.loadDocument(path)
}
func (u *UI) loadDocument(path string) {
	if isWorkbook(path) {
		choice, err := findOffice()
		if u.fail(err) {
			return
		}
		u.importing = &workbookImport{path: path, office: choice}
		u.wake()
		return
	}
	d, e := loadPDF(path)
	if u.fail(e) {
		return
	}
	if d.signed {
		u.message("PDF Stamp", tr.signedPDF)
	}
	u.setDoc(d)
}
func (u *UI) export()     { u.save(false) }
func (u *UI) exportPage() { u.save(true) }
func (u *UI) save(current bool) {
	if !u.doc.canExport() {
		return
	}
	name := filepath.Base(u.doc.Path)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	if current {
		name += fmt.Sprintf(tr.pageSuffix, u.doc.Page+1)
	} else if len(u.doc.Items) > 0 {
		name += tr.markedSuffix
	}
	u.chooseSave(name+".pdf", "pdf", func(path string) {
		if !u.fail(u.doc.savePDF(path, current)) {
			u.notice(fmt.Sprintf(tr.saved, path))
		}
	})
}
func (u *UI) insert(a Asset, pos *point) {
	if u.doc == nil {
		u.notice(tr.openFirst)
		return
	}
	im, e := u.lib.load(a.ID)
	if u.fail(e) {
		return
	}
	// Multiple uses of the same graphic share a single PDF image resource.
	for _, v := range u.doc.Items {
		if v.ID == a.ID && im.Rect == v.Img.Rect && bytes.Equal(im.Pix, v.Img.Pix) {
			im = v.Img
			break
		}
	}
	z, e := u.doc.size(u.doc.Page)
	if u.fail(e) {
		return
	}
	center := z.mul(.5)
	if pos != nil {
		center = *pos
	} else if u.view.scale > 0 {
		center = u.view.local(u.view.center)
	}
	u.doc.place(Placement{ID: a.ID, Name: a.Name, Img: im, W: a.Width * pt, Pos: center, Opacity: 1})
	if !u.fail(u.lib.used(a.ID)) {
		u.fail(u.reload())
	}
	u.notice(fmt.Sprintf(tr.added, a.Name))
}
func (u *UI) demo() {
	b, _ := samples.ReadFile("examples/invoice.pdf")
	d, e := parsePDF(tr.demoFilename, b)
	if u.fail(e) {
		return
	}
	u.setDoc(d)
	for _, p := range []struct {
		file, name        string
		x, y, mm, degrees float64
	}{
		{"signature", tr.demoSignature, 232, 612, 47, 3}, {"stamp", tr.demoStamp, 456, 621, 40, -12},
	} {
		data, _ := samples.ReadFile("examples/" + p.file + ".jpg")
		im, _, e := image.Decode(bytes.NewReader(data))
		if u.fail(e) {
			return
		}
		clean, e := trim(process(resize(im, 2400), normal))
		if u.fail(e) {
			return
		}
		d.place(Placement{Name: p.name, Img: clean, Pos: point{p.x, p.y}, W: p.mm * pt, Angle: p.degrees, Opacity: 1})
	}
	d.saved = d.copyState().Items
	u.notice(tr.demoHint)
}
func (u *UI) frame(s surface) {
	bg := s
	bg.ctx = s.Disabled()
	if u.startupErr != nil {
		s.box(0, 0, s.w, s.h, 0, mild)
		u.startupPanel(s)
		return
	}
	if u.closing != closeIdle || u.prompt != nil || u.picker != nil {
		u.scene(bg)
	} else {
		u.scene(s)
		return
	}
	switch {
	case u.closing != closeIdle:
		u.closePanel(s)
	case u.prompt != nil:
		u.prompt.layout(s)
	case u.picker != nil:
		u.picker.layout(s)
	}
}

func (u *UI) scene(s surface) {
	if u.tour != nil {
		u.tour.layout(s)
		return
	}
	if u.showKeys {
		background := s
		background.ctx = s.Disabled()
		u.workspace(background)
		u.shortcutPanel(s)
		return
	}
	if u.importing == nil && u.view.mode == "" && (u.edit == nil || !u.edit.drag) && pressed(s, key.NameF1, 0) {
		u.showKeys = true
		u.wake()
	}
	u.workspace(s)
}

func (u *UI) workspace(s surface) {
	s.box(0, 0, s.w, s.h, 0, mild)
	if u.importing != nil {
		u.importPanel(s)
		return
	}
	if u.edit != nil {
		u.edit.layout(s)
		return
	}
	u.keys(s)
	d := u.doc
	s.box(0, 0, s.w, 64, 0, dark)
	s.box(20, 14, 36, 36, 10, mint)
	s.ico(27, 21, 22, iPen, dark)
	s.label(66, 0, 115, 64, 20, "PDF Stamp", white, true)
	u.shortcutButton(s, 185)
	if s.button("open", 373, 14, 147, 36, tr.openFile, iOpen, inverse) {
		u.after = func() { u.open("") }
	}
	if s.button("tutorial", 233, 14, 128, 36, tr.tour, iSchool, inverse) {
		u.after = func() { u.tour = &tutorial{} }
	}
	saveStyle := darkOff
	if d != nil {
		name := filepath.Base(d.Path)
		if d.dirty() {
			name += "  •"
		}
		if u.config.Decorated || u.config.Mode == app.Fullscreen || u.spot != nil {
			s.label(538, 0, s.w-836, 64, 14, name, white, false)
		}
		if d.canExport() {
			saveStyle = accent
		}
		s.historyButtons("", s.w-286, len(d.past) > 0, len(d.future) > 0, d.undo)
	}
	if s.button("save", s.w-184, 14, 164, 36, tr.savePDF, iSave, saveStyle) {
		u.after = u.export
	}
	left := 258.0
	right := 0.0
	if d != nil {
		right = 230
	}
	body := s.h - 64 - 32
	lib, t := s.at(0, 64, left, body)
	u.library(lib)
	t.Pop()
	center, t := s.at(left, 64, s.w-left-right, body)
	center.box(0, 0, center.w, body, 0, desk)
	if d == nil {
		u.welcome(center)
	} else {
		u.canvas(center)
	}
	t.Pop()
	if d != nil {
		props, t := s.at(s.w-right, 64, right, body)
		u.inspector(props)
		t.Pop()
	}
	if u.spot != nil { // The tutorial has its own navigation and hints.
		return
	}
	s.box(0, s.h-32, s.w, 32, 0, white)
	s.box(0, s.h-32, s.w, 1, 0, edge)
	msg := ""
	if d == nil {
		msg = fmt.Sprintf(tr.localLibrary, filepath.Dir(u.lib.path))
	}
	fg := muted
	if s.Now.Before(u.expires) && u.status != "" {
		msg = u.status
		fg = green
		s.Execute(op.InvalidateCmd{At: u.expires})
	}
	if msg != "" {
		s.label(16, s.h-32, s.w-225, 32, 12, msg, fg, false)
	} else {
		s.shortcutHints()
	}
	if d.canExport() && d.PDF.NumPages() > 1 {
		if s.button("savePage", s.w-205, s.h-30, 190, 28, tr.savePage, iSave, chosen) {
			u.after = u.exportPage
		}
	} else if d != nil {
		s.txt(s.w-180, s.h-32, 162, 32, 12, fmt.Sprintf(tr.totalItems, len(d.Items)), muted, false, text.End)
	}
	if a := u.dragAsset; a != nil {
		p := u.dragPoint.sub(logicalPoint(s.offset, s.dp))
		v := &u.view
		local := v.local(u.dragPoint.sub(logicalPoint(v.windowOffset, s.dp)))
		thumb := u.rows[a.ID].thumb
		if v.scale > 0 && v.contains(local) {
			ratio := float64(thumb.Size().Y) / float64(thumb.Size().X)
			w := min(a.Width*pt, v.size.X, v.size.Y/ratio)
			h := w * ratio
			center := point{clamp(local.X, w/2, v.size.X-w/2), clamp(local.Y, h/2, v.size.Y-h/2)}
			pos := logicalPoint(v.windowOffset.Sub(s.offset), s.dp).add(v.origin).add(center.mul(v.scale))
			w *= v.scale
			h *= v.scale
			s.image(thumb, pos.X-w/2, pos.Y-h/2, w, h)
			s.border(pos.X-w/2, pos.Y-h/2, w, h, 1, blue)
		} else {
			s.box(p.X-48, p.Y-28, 96, 56, 10, white)
			s.border(p.X-48, p.Y-28, 96, 56, 10, blue)
			s.contain(thumb, p.X-43, p.Y-23, 86, 46)
		}
	}
}
func darkEnabled(ok bool) int {
	if ok {
		return inverse
	}
	return darkOff
}
func (u *UI) welcome(s surface) {
	x, y := s.w/2, s.h/2-40
	s.box(x-67, y-139, 129, 152, 13, rgb(0xd6dfeb))
	s.box(x-54, y-150, 122, 153, 12, white)
	s.box(x-36, y-128, 48, 7, 3, blue)
	for i, k := range []float64{84, 75, 80, 46} {
		s.box(x-36, y-101+float64(i)*14, k, 5, 2, edge)
	}
	s.circle(x+34, y-25, 29, tint)
	s.circle(x+34, y-25, 23, blue)
	s.ico(x+21, y-38, 26, iCheck, white)
	s.mid(8, y+32, s.w-16, 45, 25, tr.welcome, ink, true)
	s.mid(8, y+82, s.w-16, 26, 15, tr.welcomeHint, muted, false)
	if s.button("start", x-171, y+140, 155, 44, tr.openFile, iOpen, primary) {
		u.after = func() { u.open("") }
	}
	if s.button("demo", x-4, y+140, 175, 44, tr.openExample, iPDF, light) {
		u.after = u.demo
	}
	s.mid(8, y+218, s.w-16, 22, 12, tr.localProcessing, green, false)
}
func (u *UI) keys(s surface) {
	d := u.doc
	typing := s.Focused(&u.search) || u.props.typing(s)
	for _, k := range []key.Name{"O", "S", "D", "X", "C", "V", "Z", "Y", key.NamePageUp, key.NamePageDown, key.NameEscape, key.NameDeleteBackward, key.NameDeleteForward, key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
		if typing && k != "O" && k != "S" && k != key.NameEscape {
			continue
		}
		f := key.Filter{Name: k, Optional: key.ModShift | key.ModCtrl | key.ModCommand}
		if len(k) == 1 {
			f.Required = key.ModShortcut
		}
		for {
			ev, ok := s.Event(f)
			if !ok {
				break
			}
			e := ev.(key.Event)
			if e.State != key.Press {
				continue
			}
			if u.view.mode != "" {
				if k == key.NameEscape {
					d.snapshot = u.view.before
					u.view.pan = u.view.initialPan
					u.view.mode = ""
					u.view.before = snapshot{}
					u.wake()
				}
				continue
			}
			if k == "O" {
				u.after = func() { u.open("") }
				continue
			}
			if k == key.NameEscape {
				s.Execute(key.FocusCmd{})
				if d != nil {
					d.Selected = -1
				}
				continue
			}
			if d == nil {
				continue
			}
			p := d.current()
			switch k {
			case "S":
				u.after = u.export
				if e.Modifiers.Contain(key.ModShift) && d.PDF.NumPages() > 1 {
					u.after = u.exportPage
				}
			case "Z", "Y":
				d.undo(k == "Y" || e.Modifiers.Contain(key.ModShift))
			case key.NamePageUp:
				u.goPage(d.Page - 1)
			case key.NamePageDown:
				u.goPage(d.Page + 1)
			case key.NameDeleteForward, key.NameDeleteBackward:
				d.del()
			case "C", "X":
				if p != nil {
					v := *p
					u.clipboard = &v
					if k == "X" {
						d.del()
					}
				}
			case "V":
				if u.clipboard != nil {
					u.duplicate(*u.clipboard)
				}
			case "D":
				if p != nil {
					u.duplicate(*p)
				}
			default:
				if p == nil {
					continue
				}
				before := d.copyState()
				delta := .25 * pt
				if e.Modifiers.Contain(key.ModShift) {
					delta = 2 * pt
				}
				switch k {
				case key.NameLeftArrow:
					p.Pos.X -= delta
				case key.NameRightArrow:
					p.Pos.X += delta
				case key.NameUpArrow:
					p.Pos.Y -= delta
				case key.NameDownArrow:
					p.Pos.Y += delta
				}
				size, _ := d.size(d.Page)
				p.fit(size)
				d.record(before)
			}
			u.wake()
		}
	}
}
func (u *UI) duplicate(p Placement) {
	if p.Page == u.doc.Page {
		p.Pos = p.Pos.add(point{12, 12})
	}
	u.doc.place(p)
}
func (u *UI) goPage(n int) {
	d := u.doc
	if n >= 0 && n < d.PDF.NumPages() && n != d.Page {
		d.Page = n
		d.Selected = -1
		u.view.pan = point{}
		u.wake()
	}
}
