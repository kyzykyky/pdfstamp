//go:build linux && cgo

package main

import "testing"

func TestDropURIs(t *testing.T) {
	u := &UI{drops: make(chan string, 1)}
	linuxDropTarget.Store(u)
	defer linuxDropTarget.Store(nil)
	for input, want := range map[string]string{
		"# comment\r\nfile:///tmp/%D0%9C%201.xls\r\n": "/tmp/М 1.xls",
		"file://localhost/home/me/photo.JPG":          "/home/me/photo.JPG",
		"file:///a.pdf\nfile:///b.pdf":                "",
		"file://server/share/a.pdf":                   "",
		"https://example.org/a.pdf":                   "",
	} {
		dropURIs(input)
		if got := <-u.drops; got != want {
			t.Fatalf("%q: got %q", input, got)
		}
	}
}
