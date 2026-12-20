//go:build !windows

package main

import (
	"os"
	"path/filepath"
)

func places(home string) []place {
	out := []place{{tr.homeDir, home}}
	for _, v := range []place{{tr.downloadsDir, "Downloads"}, {tr.desktopDir, "Desktop"}, {tr.docsDir, "Documents"}, {"Volumes", "/Volumes"}} {
		if !filepath.IsAbs(v.path) {
			v.path = filepath.Join(home, v.path)
		}
		if info, err := os.Stat(v.path); err == nil && info.IsDir() {
			out = append(out, v)
		}
	}
	return append(out, place{"/", "/"})
}
