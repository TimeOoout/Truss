//go:build !windows

// 本文件（daemon_unix.go）：Unix/macOS 后台宿主以 setsid 脱离终端。
//
// truss: v2.5.3-alpha
package main

import (
	"os/exec"
	"syscall"
)

func detachProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
