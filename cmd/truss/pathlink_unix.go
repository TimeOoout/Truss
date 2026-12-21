//go:build !windows

// 本文件（pathlink_unix.go）：判断路径项是否为符号链接。
//
// truss: v2.5.6-beta.1
package main

import "os"

func isLinkLike(fi os.FileInfo) bool {
	return fi != nil && fi.Mode()&os.ModeSymlink != 0
}
