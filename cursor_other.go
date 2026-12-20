//go:build !windows && ((!darwin && !linux) || !cgo)

package main

func (*UI) trackWindow(any) {}
