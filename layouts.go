package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"gioui.org/op"
	bolt "go.etcd.io/bbolt"
)

// Documents live outside library.db so sharing the stamp library never
// includes invoices. Only the manifest changes when an object moves.
type layoutInfo struct {
	ID, Path         string
	Created, Updated int64
	Pages, Count     int
}
type layoutState struct {
	layoutInfo
	Page, Next int
	Dirt       map[int]int
	Objects    []layoutObject
}
type layoutObject struct {
	Order, Resource   int
	ID, Name          string
	Page              int
	Pos               point
	W, Angle, Opacity float64
	Dirt, Blur        int
	Filters           settings
	Recipe            *recipe
}
type layoutSession struct {
	id         string
	deferredID string
	created    int64
	saved      snapshot
	due        time.Time
	failed     bool
}

func (u *UI) unsaved() bool {
	d := u.doc
	if d != nil && d.session.id != "" && !u.lib.autosave {
		return d.dirty() && (!slices.Equal(d.Items, d.session.saved.Items) || !maps.Equal(d.dirt, d.session.saved.dirt))
	}

	if d != nil && d.session.id != "" {
		return d.pendingLayout()
	}
	return d.dirty()
}
func (d *Document) pendingLayout() bool {
	if d == nil || d.session.id == "" {
		return false
	}
	old := d.session.saved
	return d.Page != old.Page || !slices.Equal(d.Items, old.Items) || !maps.Equal(d.dirt, old.dirt)
}
func (l *Library) layoutsPath() string { return filepath.Join(filepath.Dir(l.path), "layouts.db") }
func (l *Library) layoutsDB(write bool, fn func(*bolt.Tx) error) error {
	path := l.layoutsPath()
	db, err := bolt.Open(path, 0600, &bolt.Options{ReadOnly: !write, Timeout: time.Second})
	if err != nil {
		return err
	}
	defer db.Close()
	if write {
		return db.Update(fn)
	}
	return db.View(fn)
}

var manifest = []byte("state-v1")

func (l *Library) layouts() (list []layoutInfo, err error) {
	err = l.layoutsDB(false, func(tx *bolt.Tx) error {
		return tx.ForEach(func(_ []byte, b *bolt.Bucket) error {
			var info layoutInfo
			if e := json.Unmarshal(b.Get(manifest), &info); e != nil {
				return e
			}
			if info.Created == 0 {
				info.Created = info.Updated
			}
			list = append(list, info)
			return nil
		})
	})
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Updated > list[j].Updated })
	return
}
func layoutID(d *Document) string {
	h := sha256.New()
	path, _ := filepath.Abs(d.Path)
	fmt.Fprintf(h, "%s%c%d:", path, 0, len(d.book))
	h.Write(d.book)
	h.Write(d.pdfData)
	return fmt.Sprintf("%x", h.Sum(nil))
}
func (l *Library) saveLayout(d *Document) error {
	id := d.session.id
	now := time.Now().UnixNano()
	created := d.session.created
	if created == 0 {
		created = now
	}
	state := layoutState{layoutInfo: layoutInfo{ID: id, Path: d.Path, Created: created, Updated: now, Pages: d.PDF.NumPages(), Count: len(d.Items)}, Page: d.Page, Next: d.nextOrder, Dirt: d.dirt}
	err := l.layoutsDB(true, func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(id))
		if b == nil {
			var err error
			b, err = tx.CreateBucket([]byte(id))
			if err != nil {
				return err
			}
			if err = b.Put([]byte("pdf"), d.pdfData); err != nil {
				return err
			}
			if d.book != nil {
				if err = b.Put([]byte("book"), d.book); err != nil {
					return err
				}
			}
		}
		type resource struct {
			im     *image.NRGBA
			source *editSource
		}
		refs := map[resource]int{}
		used := map[string]bool{}
		savePNG := func(key string, im *image.NRGBA) error {
			used[key] = true
			if b.Get([]byte(key)) != nil {
				return nil
			}
			data, e := encodePNG(im)
			if e != nil {
				return e
			}
			return b.Put([]byte(key), data)
		}
		for _, p := range d.Items {
			key := resource{p.Img, p.source}
			ref, ok := refs[key]
			if !ok {
				ref = p.order
				refs[key] = ref
				if err := savePNG(fmt.Sprintf("img/%d", ref), p.Img); err != nil {
					return err
				}
				if p.source != nil {
					if err := savePNG(fmt.Sprintf("src/%d", ref), p.source.src); err != nil {
						return err
					}
				}
			}
			o := layoutObject{Order: p.order, Resource: ref, ID: p.ID, Name: p.Name, Page: p.Page, Pos: p.Pos, W: p.W, Angle: p.Angle, Opacity: p.Opacity, Dirt: p.Dirt, Blur: p.Blur, Filters: p.filters}
			if p.source != nil {
				o.Recipe = &p.source.recipe
			}
			state.Objects = append(state.Objects, o)
		}
		var unused [][]byte
		if err := b.ForEach(func(k, _ []byte) error {
			if (bytes.HasPrefix(k, []byte("img/")) || bytes.HasPrefix(k, []byte("src/"))) && !used[string(k)] {
				unused = append(unused, bytes.Clone(k))
			}
			return nil
		}); err != nil {
			return err
		}
		for _, k := range unused {
			if err := b.Delete(k); err != nil {
				return err
			}
		}
		data, err := json.Marshal(state)
		if err != nil {
			return err
		}
		return b.Put(manifest, data)
	})
	if err == nil {
		d.session = layoutSession{id: id, created: created, saved: d.copyState()}
	}
	return err
}
func (l *Library) loadLayout(id string) (d *Document, err error) {
	err = l.layoutsDB(false, func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(id))
		if b == nil {
			return os.ErrNotExist
		}
		var st layoutState
		if e := json.Unmarshal(b.Get(manifest), &st); e != nil {
			return e
		}
		var e error
		d, e = parsePDF(st.Path, bytes.Clone(b.Get([]byte("pdf"))))
		if e != nil {
			return e
		}
		if st.Page < 0 || st.Page >= d.PDF.NumPages() {
			return errors.New(tr.damagedArchive)
		}
		d.Page, d.nextOrder, d.dirt = st.Page, st.Next, st.Dirt
		read := func(key string) (*image.NRGBA, error) {
			im, e := png.Decode(bytes.NewReader(b.Get([]byte(key))))
			if e != nil {
				return nil, e
			}
			return resize(im, 2400), nil
		}
		refs := map[int]Placement{}
		for _, o := range st.Objects {
			if o.Page < 0 || o.Page >= d.PDF.NumPages() {
				return errors.New(tr.damagedArchive)
			}
			p := Placement{order: o.Order, ID: o.ID, Name: o.Name, Page: o.Page, Pos: o.Pos, W: o.W, Angle: o.Angle, Opacity: o.Opacity, Dirt: o.Dirt, Blur: o.Blur, filters: o.Filters}
			if ref, ok := refs[o.Resource]; ok {
				p.Img, p.source = ref.Img, ref.source
			} else {
				p.Img, e = read(fmt.Sprintf("img/%d", o.Resource))
				if e != nil {
					return e
				}
				if o.Recipe != nil {
					src, e := read(fmt.Sprintf("src/%d", o.Resource))
					if e != nil {
						return e
					}
					p.source = &editSource{*o.Recipe, src}
				}
				refs[o.Resource] = p
			}
			d.Items = append(d.Items, p)
		}
		if st.Created == 0 {
			st.Created = st.Updated
		}
		d.session = layoutSession{id: id, created: st.Created, saved: d.copyState()}
		d.saved = slices.Clone(d.Items)
		d.savedDirt = maps.Clone(d.dirt)
		return nil
	})
	return
}
func (l *Library) original(id, path string) error {
	return l.layoutsDB(false, func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(id))
		if b == nil {
			return os.ErrNotExist
		}
		data := b.Get([]byte("book"))
		if data == nil {
			data = b.Get([]byte("pdf"))
		}
		return writeSafe(path, data)
	})
}
func (u *UI) flushLayout() bool {
	if !u.doc.pendingLayout() || !u.lib.autosave {
		return true
	}
	if err := u.lib.saveLayout(u.doc); err != nil {
		u.doc.session.failed = true
		u.message(tr.errorTitle, fmt.Sprintf(tr.layoutError, err))
		return false
	}
	if u.showLayouts {
		u.refreshLayouts()
	}
	u.wake()
	return true
}
func (u *UI) autoLayout(s surface) {
	d := u.doc
	if !d.pendingLayout() || !u.lib.autosave || d.session.failed || u.view.mode != "" || u.prompt != nil || u.props.adjusting || u.props.filtering || u.pagePanel.slider.Dragging() {
		return
	}
	if d.session.due.IsZero() {
		d.session.due = s.Now.Add(550 * time.Millisecond)
	}
	if s.Now.Before(d.session.due) {
		s.Execute(op.InvalidateCmd{At: d.session.due})
		return
	}
	u.flushLayout()
}
func (u *UI) trackLayout(d *Document) {
	id := layoutID(d)
	if u.doc != nil && u.doc.session.id == id {
		u.notice(tr.layoutOpened)
		return
	}
	stored, err := u.lib.loadLayout(id)
	if err == nil {
		u.setDoc(stored)
		u.notice(tr.layoutOpened)
		return
	}
	u.setDoc(d)
	if !errors.Is(err, os.ErrNotExist) {
		u.fail(err)
		return
	}
	d.session.deferredID = id
	if u.lib.autosave {
		u.startLayout(d)
	} else {
		u.notice(tr.autosaveOff)
	}
}
func (u *UI) startLayout(d *Document) {
	d.session.id = d.session.deferredID
	if err := u.lib.saveLayout(d); err != nil {
		d.session.id = ""
		u.message(tr.errorTitle, fmt.Sprintf(tr.layoutError, err))
		return
	}
	d.book = nil
	if u.showLayouts {
		u.refreshLayouts()
	}
	u.notice(tr.layoutSaved)
}
