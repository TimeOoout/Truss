//go:build windows

// 本文件（pathlink_windows.go）：判断路径项是否为 symlink/junction 等重解析点（CR-293）。
//
// truss: v2.5.6-beta.1
package main

import (
	"os"
	"syscall"
)

func isLinkLike(fi os.FileInfo) bool {
	if fi == nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if data, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		// FILE_ATTRIBUTE_REPARSE_POINT：junction 的 Lstat 不一定带 ModeSymlink。
		return data.FileAttributes&0x400 != 0
	}
	return false
}
