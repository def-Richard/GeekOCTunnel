//go:build !windows

package main

import (
	"github.com/ebitengine/purego"
	"os/exec"
	"path/filepath"
	"runtime"
)

func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}
func configureChild(cmd *exec.Cmd) {}
func nativePaths(dir string) (string, string) {
	if runtime.GOOS == "darwin" {
		return dir, filepath.Join(dir, "../Frameworks/libgeekoctunnel_session.dylib")
	}
	dir = filepath.Join(dir, "native")
	return dir, filepath.Join(dir, "libgeekoctunnel_session.so")
}
