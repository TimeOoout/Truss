//go:build !windows

// 本文件（alive_other.go）：非 Windows 上的 PID 存活判断。
//
// 技术路线：signal 0 探测；只有 ESRCH 才算已死。
// 用于锁文件残留清理（拿不到锁时先看占用者是否还活着）。
//
// truss: v1.0.9-rc.3

package host

import (
	"errors"
	"syscall"
)

// processAlive 判断 PID 是否还活着（Unix：signal 0）。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || !errors.Is(err, syscall.ESRCH)
}
