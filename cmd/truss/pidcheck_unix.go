//go:build !windows

// 本文件（pidcheck_unix.go）：停止 daemon 前校验 PID 可执行映像仍是当前 truss（CR-246）。
//
// truss: v2.5.6-beta.1
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func processImageMatches(pid int) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	got, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return false
	}
	return filepath.Clean(got) == filepath.Clean(exe)
}
