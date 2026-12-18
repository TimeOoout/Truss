//go:build !windows

// 本文件（reparse_other.go）：非 Windows 重解析点探测的占位实现。
//
// 技术路线：只有符号链接，由 checkReal 的 ModeSymlink 分支覆盖，这里恒为 false。
//
// truss: v2.0.0-alpha

package capability

// hasReparsePoint 在非 Windows 平台恒为 false：
// 符号链接由 os.Lstat 的 ModeSymlink 位负责识别。
func hasReparsePoint(path string) (bool, error) {
	return false, nil
}
