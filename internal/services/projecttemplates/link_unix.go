//go:build !windows

// 本文件（link_unix.go）：判断路径项是否为符号链接（0112 收尾）。
//
// truss: v2.7.9-alpha
package projecttemplates

import "os"

func isLinkLike(fi os.FileInfo) bool {
	return fi != nil && fi.Mode()&os.ModeSymlink != 0
}
