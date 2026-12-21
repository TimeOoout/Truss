//go:build windows

// 本文件（tty_windows.go）：判断 stdin 是否为真正的 Windows 控制台；NUL/管道不算。
//
// truss: v2.5.3-alpha
package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func stdinIsTerminal() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil
}
