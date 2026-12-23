//go:build !windows

// 本文件（filelinks_unix.go）：POSIX 硬链接数检测（CR-131）。
//
// truss: v2.2.0-alpha
package devbuiltins

import (
	"os"
	"syscall"
)

func hasMultipleHardLinks(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false, nil
	}
	return st.Nlink > 1, nil
}
