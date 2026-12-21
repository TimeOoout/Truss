//go:build windows

// 本文件（daemon_windows.go）：Windows 后台宿主以 DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP 脱离终端。
//
// truss: v2.5.3-alpha
package main

import (
	"os/exec"
	"syscall"
)

func detachProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200}
}
