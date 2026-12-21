//go:build !windows

// 本文件（tty_unix.go）：判断 stdin 是否为 Unix 终端（ioctl TCGETS）；/dev/null/管道不算。
//
// truss: v2.5.3-alpha
package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func stdinIsTerminal() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS)
	return err == nil
}
