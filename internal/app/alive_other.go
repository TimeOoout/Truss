//go:build !windows

package app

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
