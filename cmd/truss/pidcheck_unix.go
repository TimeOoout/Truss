//go:build !windows

// 本文件（pidcheck_unix.go）：停止 daemon 前校验 PID 可执行映像仍是当前 truss（CR-246），
// 以及实例注册表实时核对用的进程存活探测。
//
// truss: v2.7.9-alpha
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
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

// processAlive 报告 pid 是否仍存在（signal 0 只做存在性检查）。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
