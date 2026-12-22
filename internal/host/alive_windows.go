//go:build windows

// 本文件（alive_windows.go）：Windows 上的 PID 存活判断。
//
// 技术路线：OpenProcess 拿得到句柄即活着；os.FindProcess 在 Windows 上总是成功，不能用。
//
// truss: v1.0.9-rc.3

package host

import "syscall"

// processAlive 判断 PID 是否还活着。
//
// 为什么不用 os.FindProcess：Windows 上它总是成功，拿到的句柄要再查退出码
// 才能知道进程是否存活。这里直接调 OpenProcess：
// 拿得到句柄 = 活着；ERROR_INVALID_PARAMETER = PID 不存在。
var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess = kernel32.NewProc("OpenProcess")
	procCloseHandle = kernel32.NewProc("CloseHandle")
)

const (
	processQueryLimitedInformation = 0x1000
	errorInvalidParameter          = 87
)

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, _, err := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == errorInvalidParameter {
			return false
		}
		// 权限不足等其它错误：保守地当作"活着"，避免误删别人的锁。
		return true
	}
	_, _, _ = procCloseHandle.Call(h)
	return true
}
