//go:build windows

// 本文件（reparse_windows.go）：Windows 重解析点（junction / symlink）属性探测。
//
// 技术路线：直接问 Win32 的 GetFileAttributesW，因为 junction 不是 ModeSymlink；
// 只有宿主调用，不跨进程。
//
// truss: v2.0.0-alpha

package capability

import (
	"syscall"
	"unsafe"
)

// Go 的 os.Lstat 在 Windows 上**不把 junction 标成 ModeSymlink**，
// EvalSymlinks 对 junction 的子路径还会报 PATH_NOT_FOUND。
// 所以直接问 Win32：这个文件属性里有没有「重解析点」位。
var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetFileAttributesW = kernel32.NewProc("GetFileAttributesW")
)

const (
	invalidFileAttributes     = 0xFFFFFFFF
	fileAttributeReparsePoint = 0x400
)

// hasReparsePoint 判断路径是否是重解析点（symlink / junction / mount point）。
func hasReparsePoint(path string) (bool, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}

	r, _, callErr := procGetFileAttributesW.Call(uintptr(unsafe.Pointer(p)))
	if uint32(r) == invalidFileAttributes {
		if callErr != nil && callErr != syscall.Errno(0) {
			return false, callErr
		}
		return false, nil
	}
	return uint32(r)&fileAttributeReparsePoint != 0, nil
}
