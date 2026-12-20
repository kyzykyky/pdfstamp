//go:build !windows

package main

import (
	"context"
	"os/exec"
	"syscall"
)

func excelConverter() nativeConverter { return nil }

func officePaths() []string {
	return []string{"/Applications/LibreOffice.app/Contents/MacOS/soffice", "libreoffice", "soffice", "/usr/lib/libreoffice/program/soffice"}
}

func runOffice(ctx context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	defer stop()
	return cmd.Wait()
}
