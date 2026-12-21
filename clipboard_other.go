//go:build !windows && ((!darwin && !linux) || !cgo)

package main

import "errors"

func (*UI) clipVersion() uint64            { return 0 }
func (*UI) readClip() (clipContent, error) { return clipContent{}, errors.New(tr.clipEmpty) }
