package main

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/widget"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type place struct{ name, path string }
type fileEntry struct {
	name  string
	dir   bool
	click widget.Clickable
}
type directory struct {
	path  string
	items []*fileEntry
	err   error
}
type filePicker struct {
	title, dir, ext       string
	formats               []string
	accept                func(string)
	address, name, folder widget.Editor
	creating              bool
	places                []place
	links, list           widget.List
	entries               []*fileEntry
	loading               <-chan directory
}

func (u *UI) chooseSave(name, ext string, done func(string)) {
	u.pick(tr.saveCopy, ext, name, done)
}

func (u *UI) pick(title, formats, name string, done func(string)) {
	home, err := os.UserHomeDir()
	if err != nil {
		home, _ = os.Getwd()
	}
	p := &filePicker{title: title, dir: home, formats: strings.Fields(formats), places: places(home), accept: done}
	p.links.Axis = layout.Vertical
	p.list.Axis = layout.Vertical
	if name != "" {
		p.name.SetText(name)
		p.ext = "." + formats
	}
	u.picker = p
	dir := u.lastDir
	if dir == "" {
		dir = home
	}
	p.browse(u, dir)
	u.wake()
}

func allowedFile(name string, formats []string) bool {
	return slices.Contains(formats, strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), "."))
}

func readDir(path string, formats []string) directory {
	entries, err := os.ReadDir(path)
	result := directory{path: path, err: err}
	for _, entry := range entries {
		name := entry.Name()
		dir := entry.IsDir()
		if entry.Type()&os.ModeSymlink != 0 {
			info, e := os.Stat(filepath.Join(path, name))
			if e != nil {
				continue
			}
			dir = info.IsDir()
		}
		if dir || allowedFile(name, formats) {
			result.items = append(result.items, &fileEntry{name: name, dir: dir})
		}
	}
	sort.SliceStable(result.items, func(i, j int) bool {
		a, b := result.items[i], result.items[j]
		if a.dir != b.dir {
			return a.dir
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	return result
}

// Each request has its own buffered channel. A slow drive cannot block the UI
// or overwrite a newer navigation after the user switches folders.
func (p *filePicker) browse(u *UI, path string) {
	path = filepath.Clean(path)
	p.address.SetText(path)
	p.creating = false
	ch := make(chan directory, 1)
	p.loading = ch
	u.wake()
	go func() { ch <- readDir(path, p.formats); u.wake() }()
}
func (p *filePicker) loaded(u *UI, res directory) {
	p.loading = nil
	if res.err != nil {
		p.address.SetText(p.dir)
		u.fail(res.err)
		return
	}
	p.dir = res.path
	p.entries = res.items
	p.list.Position = layout.Position{}
	if p.ext == "" {
		p.name.SetText("")
	}
}
func (p *filePicker) resolve(value string) string {
	value = strings.Trim(value, "\"")
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(p.dir, value)
}
func (p *filePicker) submit(u *UI, address bool) {
	if address || p.address.Text() != p.dir {
		if strings.TrimSpace(p.address.Text()) == "" {
			u.message(tr.errorTitle, tr.badName)
			return
		}
		p.browse(u, p.resolve(p.address.Text()))
		return
	}
	if p.creating {
		name := p.folder.Text()
		if strings.TrimSpace(name) == "" || name == "." || name == ".." || filepath.Base(name) != name {
			u.message(tr.errorTitle, tr.badName)
			return
		}
		path := filepath.Join(p.dir, name)
		if !u.fail(os.Mkdir(path, 0755)) {
			p.browse(u, path)
		}
		return
	}
	value := p.name.Text()

	if strings.TrimSpace(value) == "" {
		u.message(tr.errorTitle, tr.badName)
		return
	}
	path := p.resolve(value)
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		p.browse(u, path)
		return
	}
	if p.ext != "" && !strings.EqualFold(filepath.Ext(path), p.ext) {
		path += p.ext
		info, err = os.Stat(path)
	}
	if err != nil && (p.ext == "" || !os.IsNotExist(err)) {
		u.fail(err)
		return
	}
	if !allowedFile(path, p.formats) || (info != nil && !info.Mode().IsRegular()) {
		u.message(tr.errorTitle, tr.badName+"\n"+p.formatLabel())
		return
	}
	finish := func() {
		u.lastDir = filepath.Dir(path)
		u.picker = nil
		p.accept(path)
		u.wake()
	}
	if p.ext != "" && info != nil {
		u.ask(fmt.Sprintf(tr.confirmReplace, filepath.Base(path)), tr.replaceFile, finish)
		return
	}
	finish()
}
func (p *filePicker) formatLabel() string {
	return tr.formats + "  ·  " + strings.ToUpper(strings.Join(p.formats, ", "))
}
