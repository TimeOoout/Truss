//go:build windows

// 本文件（console_windows.go）：Windows 下隐藏 Truss 拉起的控制台子进程窗口。
//
// 背景：python.exe / py.exe / pip / venv 等控制台程序在没有隐藏窗口标志时，每个子进程
// 都会弹出黑框。插件主进程、Python 探活和 venv/pip 辅助进程统一走 HideConsole：
// SysProcAttr.HideWindow + CREATE_NO_WINDOW（保留调用方已有的其它标志）。
//
// truss: v2.7.4-alpha

package runtime

import (
	"os/exec"
	"syscall"
)

// createNoWindow 是 Windows CreateProcess 的 CREATE_NO_WINDOW 标志。
const createNoWindow = 0x08000000

// HideConsole 让 cmd 启动的子进程不创建控制台窗口；保留调用方已有的 SysProcAttr 标志。
func HideConsole(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
