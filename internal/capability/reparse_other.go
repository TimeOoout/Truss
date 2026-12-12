//go:build !windows

package capability

// hasReparsePoint 在非 Windows 平台恒为 false：
// 符号链接由 os.Lstat 的 ModeSymlink 位负责识别。
func hasReparsePoint(path string) (bool, error) {
	return false, nil
}
