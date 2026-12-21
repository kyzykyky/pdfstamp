package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Asset struct {
	ID, Name      string
	Width         float64
	Created, Used int64
	Count         int
	Thumb         []byte
	Recipe        *recipe `json:",omitempty"`
}
type Library struct {
	db       *bolt.DB
	path     string
	autosave bool
}

var preferences = []byte("preferences-v1")
var autosaveKey = []byte("layout-autosave")
var assets = []byte("library-v1")
var sources = []byte("sources-v1")
var pictures = []byte("pictures-v1")

func storagePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" && filepath.Base(dir) == "MacOS" {
		dir = filepath.Clean(filepath.Join(dir, "../../.."))
	}
	portable := filepath.Join(dir, "data")
	if st, err := os.Stat(portable); err == nil && st.IsDir() {
		return portable, nil
	}
	path, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if local := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && local != "" {
		path = local
	}
	return filepath.Join(path, "PDFStamp"), nil
}
func openLibrary(dir string) (*Library, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "library.db")
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	l := &Library{db: db, path: path}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, key := range [][]byte{assets, pictures, sources, preferences} {
			if _, err := tx.CreateBucketIfNotExists(key); err != nil {
				return err
			}
		}
		l.autosave = string(tx.Bucket(preferences).Get(autosaveKey)) != "off"
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return l, nil
}
func putMeta(tx *bolt.Tx, a Asset) error {
	v, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return tx.Bucket(assets).Put([]byte(a.ID), v)
}
func (l *Library) save(a Asset, img image.Image) (Asset, error) {
	a.Recipe = nil
	return l.saveImage(a, img, nil)
}
func (l *Library) saveImage(a Asset, img image.Image, source *image.NRGBA) (Asset, error) {
	var original []byte
	if source != nil {
		var err error
		original, err = encodePNG(source)
		if err != nil {
			return a, err
		}
	}
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" || len([]rune(a.Name)) > 100 {
		return a, errors.New(tr.invalidName)
	}
	if a.Width < 1 || a.Width > 500 {
		return a, errors.New(tr.invalidWidth)
	}
	data, err := encodePNG(img)
	if err != nil {
		return a, err
	}
	if a.Thumb, err = encodePNG(resize(img, 144)); err != nil {
		return a, err
	}
	err = l.db.Update(func(tx *bolt.Tx) error {
		if a.ID == "" {
			id, e := tx.Bucket(assets).NextSequence()
			if e != nil {
				return e
			}
			a.ID = fmt.Sprintf("%016x", id)
			a.Created = time.Now().UnixNano()
		}
		if original != nil {
			if e := tx.Bucket(sources).Put([]byte(a.ID), original); e != nil {
				return e
			}
		} else if e := tx.Bucket(sources).Delete([]byte(a.ID)); e != nil {
			return e
		}
		if e := tx.Bucket(pictures).Put([]byte(a.ID), data); e != nil {
			return e
		}
		return putMeta(tx, a)
	})
	return a, err
}
func (l *Library) load(id string) (im *image.NRGBA, err error) {
	return l.loadPNG(pictures, id)
}
func (l *Library) loadPNG(bucket []byte, id string) (im *image.NRGBA, err error) {
	err = l.db.View(func(tx *bolt.Tx) error {
		img, e := png.Decode(bytes.NewReader(tx.Bucket(bucket).Get([]byte(id))))
		if e != nil {
			return e
		}
		im = resize(img, 2400)
		return nil
	})
	return
}
func (l *Library) used(id string) error {
	return l.db.Update(func(tx *bolt.Tx) error {
		var a Asset
		if e := json.Unmarshal(tx.Bucket(assets).Get([]byte(id)), &a); e != nil {
			return e
		}
		a.Count++
		a.Used = time.Now().UnixNano()
		return putMeta(tx, a)
	})
}
func (l *Library) remove(id string) error {
	return l.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(assets).Delete([]byte(id)); err != nil {
			return err
		}
		if e := tx.Bucket(sources).Delete([]byte(id)); e != nil {
			return e
		}
		return tx.Bucket(pictures).Delete([]byte(id))
	})
}
func (l *Library) list() (out []Asset, err error) {
	err = l.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(assets).ForEach(func(_, v []byte) error {
			var a Asset
			if e := json.Unmarshal(v, &a); e != nil {
				return e
			}
			out = append(out, a)
			return nil
		})
	})
	return
}

// Portable exchange format. The archive stores cleaned pictures only, never source photos or documents.
type entry struct {
	Name          string
	Width         float64
	PNG           []byte
	Created, Used int64
	Count         int
}
type pack struct {
	Version int
	Items   []entry
}

func (l *Library) backup(path string) error {
	p := pack{Version: 1}
	err := l.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(assets).ForEach(func(k, v []byte) error {
			var a Asset
			if e := json.Unmarshal(v, &a); e != nil {
				return e
			}
			p.Items = append(p.Items, entry{a.Name, a.Width, bytes.Clone(tx.Bucket(pictures).Get(k)), a.Created, a.Used, a.Count})
			return nil
		})
	})
	if err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeSafe(path, data)
}

// Identify the image as it appears in the library. PNG compression, the
// display name, physical width and usage history can differ between copies.
type pictureKey struct {
	size   image.Point
	pixels [sha256.Size]byte
}

func importPicture(data []byte) (pictureKey, image.Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 2400 || cfg.Height > 2400 {
		return pictureKey{}, nil, errors.New(tr.invalidImage)
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return pictureKey{}, nil, err
	}
	// Normalize palette, grayscale and opaque PNGs to the same RGBA layout.
	n, ok := im.(*image.NRGBA)
	if !ok {
		n = resize(im, 2400)
	}
	return pictureKey{n.Rect.Size(), sha256.Sum256(n.Pix)}, n, nil
}

type importResult struct {
	added, skipped int
}

func (l *Library) restore(path string) (importResult, error) {
	data, err := readLimit(path, 256<<20)
	if err != nil {
		return importResult{}, err
	}
	var p pack
	if json.Unmarshal(data, &p) != nil || p.Version != 1 || len(p.Items) == 0 {
		return importResult{}, errors.New(tr.damagedArchive)
	}
	var result importResult
	err = l.db.Update(func(tx *bolt.Tx) error {
		seen := make(map[pictureKey]struct{})
		if err := tx.Bucket(pictures).ForEach(func(_, data []byte) error {
			key, _, err := importPicture(data)
			if err != nil {
				return fmt.Errorf(tr.verifyImage, err)
			}
			seen[key] = struct{}{}
			return nil
		}); err != nil {
			return err
		}
		for _, a := range p.Items {
			if a.Width < 1 || a.Width > 500 || len([]rune(a.Name)) > 100 || strings.TrimSpace(a.Name) == "" {
				return errors.New(tr.invalidArchive)
			}
			key, im, e := importPicture(a.PNG)
			if e != nil {
				return e
			}
			if _, exists := seen[key]; exists {
				result.skipped++
				continue
			}
			seen[key] = struct{}{}
			thumb, e := encodePNG(resize(im, 144))
			if e != nil {
				return e
			}
			id, e := tx.Bucket(assets).NextSequence()
			if e != nil {
				return e
			}
			if a.Created <= 0 {
				a.Created = time.Now().UnixNano()
			}
			m := Asset{ID: fmt.Sprintf("%016x", id), Name: a.Name, Created: a.Created, Used: a.Used, Count: max(0, a.Count), Width: a.Width, Thumb: thumb}
			if e = tx.Bucket(pictures).Put([]byte(m.ID), a.PNG); e != nil {
				return e
			}
			if e = putMeta(tx, m); e != nil {
				return e
			}
			result.added++
		}
		return nil
	})
	if err != nil {
		return importResult{}, err
	}
	return result, nil
}
