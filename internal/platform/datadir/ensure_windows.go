//go:build windows

// 本文件（ensure_windows.go）：Windows 下数据目录权限自保的平台实现。
//
// 010/012：低完整性/沙箱环境下旧 dataDir 可能被子项删除拒绝或 Medium 完整性标签挡住。
// 创建时必须带保护 DACL/Low 标签；已存在目录做只读审计与 best-effort 修复。
// 修复范围严格限定为 Truss 自有 dataDir 树。
//
// truss: v2.7.4-alpha

package datadir

// ensureForOS 在 Windows 上接管 dataDir 的创建、审计与修复。
func ensureForOS(dataDir string) (handled bool, repaired bool, err error) {
	repaired, err = ensureWindowsACL(dataDir)
	return true, repaired, err
}
