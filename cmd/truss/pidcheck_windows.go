//go:build windows

// 本文件（pidcheck_windows.go）：停止 daemon 前校验 PID 的可执行映像仍是当前 truss.exe（CR-246）。
//
// truss: v2.5.6-beta.1
package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func processImageMatches(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return false
	}
	got := syscall.UTF16ToString(buf[:n])
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(got), filepath.Clean(exe))
}
