//go:build windows

// 本文件（link_windows.go）：判断路径项是否为 symlink/junction 等重解析点（0112 收尾）。
//
// truss: v2.7.9-alpha
package projecttemplates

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
		return data.FileAttributes&0x400 != 0
	}
	return false
}
