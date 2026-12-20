package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/go-fonts/liberation/liberationsansbold"
	"github.com/go-fonts/liberation/liberationsansbolditalic"
	"github.com/go-fonts/liberation/liberationsansitalic"
	"github.com/go-fonts/liberation/liberationsansregular"
	"github.com/timzifer/cera"
)

// Workbook names only select a known family. They never become file paths.
// Faces are ordered as regular, bold, italic, bold italic.
type sheetFamily uint8

const (
	sheetArial sheetFamily = iota
	sheetCalibri
	sheetTimes
	sheetLiberation
)

func printFamily(name string) sheetFamily {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "calibri":
		return sheetCalibri
	case "times new roman":
		return sheetTimes
	case "liberation sans":
		return sheetLiberation
	default:
		return sheetArial
	}
}

type sheetFonts [4][4]func() *cera.CanvasFont

var printFonts = sync.OnceValues(func() (sheetFonts, error) {
	var fonts sheetFonts
	for face, data := range [][]byte{liberationsansregular.TTF, liberationsansbold.TTF, liberationsansitalic.TTF, liberationsansbolditalic.TTF} {
		fallback, err := cera.NewCanvasFont(data)
		if err != nil {
			return fonts, err
		}
		for family := range fonts {
			fonts[family][face] = sync.OnceValue(func() *cera.CanvasFont {
				for _, path := range printFontFiles(sheetFamily(family), face) {
					data, err := readLimit(path, 16<<20)
					if err != nil || !allowsFontSubset(data) {
						continue
					}
					if f, err := cera.NewCanvasFont(data); err == nil {
						return f
					}
				}
				return fallback
			})
		}
	}
	return fonts, nil
})

func printFontFiles(family sheetFamily, face int) []string {
	if family == sheetLiberation {
		return nil
	}
	windowsName := [3][4]string{
		{"arial", "arialbd", "ariali", "arialbi"},
		{"calibri", "calibrib", "calibrii", "calibriz"},
		{"times", "timesbd", "timesi", "timesbi"},
	}[family][face] + ".ttf"
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("SystemRoot"); filepath.IsAbs(dir) {
			return []string{filepath.Join(dir, "Fonts", windowsName)}
		}
	case "darwin":
		name := [3]string{"Arial", "Calibri", "Times New Roman"}[family] + [4]string{"", " Bold", " Italic", " Bold Italic"}[face] + ".ttf"
		return []string{"/System/Library/Fonts/Supplemental/" + name, "/Library/Fonts/" + name, "/Library/Fonts/Microsoft/" + name}
	case "linux":
		return []string{"/usr/share/fonts/truetype/msttcorefonts/" + windowsName, "/usr/share/fonts/truetype/msttcorefonts/" + strings.ToUpper(windowsName)}
	}
	return nil
}

// Cera embeds a glyph subset in the output PDF. Check the OS/2 fsType
// flags first and fall back to Liberation Sans for restricted fonts.
func allowsFontSubset(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	n := int(binary.BigEndian.Uint16(b[4:]))
	if n > (len(b)-12)/16 {
		return false
	}
	for i := range n {
		table := b[12+16*i:]
		if string(table[:4]) != "OS/2" {
			continue
		}
		start := int(binary.BigEndian.Uint32(table[8:]))
		if start < 0 || start > len(b)-10 || binary.BigEndian.Uint32(table[12:]) < 10 {
			return false
		}
		flags := binary.BigEndian.Uint16(b[start+8:])
		return flags&(0x0002|0x0100|0x0200) == 0
	}
	return false
}

// Excel stores column widths in maximum digit widths of the Normal style,
// not in the font of each individual cell. Round column boundaries to twips.
func (s *sheetPrint) setNormalFont(normal sheetStyle) error {
	fonts, err := printFonts()
	if err != nil {
		return err
	}
	if !(normal.size > 0 && normal.size <= 409) {
		normal.size = 11
	}
	font := fonts[normal.family][normal.face]()
	var width float64
	for _, digit := range "0123456789" {
		width = max(width, font.Width(string(digit), normal.size))
	}
	s.digitTwips = math.Round(width * 20)
	s.normal = normal
	return nil
}
func (s *sheetPrint) columnWidth(units float64) float64 {
	return math.Round(s.digitTwips*units) / 20
}
