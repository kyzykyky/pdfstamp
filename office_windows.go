package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func officePaths() []string {
	paths := []string{}
	add := func(dir string) {
		for _, app := range []string{"soffice.com", "soffice.exe"} {
			paths = append(paths, filepath.Join(dir, app))
		}
	}
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\soffice.exe`, registry.QUERY_VALUE); err == nil {
			path, _, _ := k.GetStringValue("")
			k.Close()
			if filepath.IsAbs(path) {
				add(filepath.Dir(path))
			}
		}
	}
	for _, base := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA", "PUBLIC"} {
		if dir := os.Getenv(base); dir != "" {
			if base == "LOCALAPPDATA" || base == "PUBLIC" {
				dir = filepath.Join(dir, "Programs")
			}
			add(filepath.Join(dir, "LibreOffice", "program"))
		}
	}
	return append(paths, "soffice.com", "soffice.exe")
}

// Terminate only the converter's private process tree on cancellation.
func runOffice(ctx context.Context, cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err = cmd.Start(); err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return err
	}
	stop := context.AfterFunc(ctx, func() { windows.TerminateJobObject(job, 1) })
	defer stop()
	return cmd.Wait()
}
