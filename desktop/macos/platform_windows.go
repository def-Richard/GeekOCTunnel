package main

import (
	"os/exec"
	"path/filepath"
	"syscall"
)

func openLibrary(path string) (uintptr, error) {
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}
func configureChild(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }
func nativePaths(dir string) (string, string) {
	return dir, filepath.Join(dir, "geekoctunnel_session.dll")
}
