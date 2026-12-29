//go:build !windows

// 本文件（console_other.go）：非 Windows 上隐藏控制台窗口是 no-op。
//
// truss: v2.7.4-alpha

package runtime

import "os/exec"

// HideConsole 在非 Windows 平台不做任何事。
func HideConsole(*exec.Cmd) {}
