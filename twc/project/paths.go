// 本文件（paths.go）：项目目录 canonical 路径 helper（供 host/roundhost 等服务层共用）。
//
// truss: v2.5.8-alpha

package project

import "path/filepath"

// CanonicalProjectDir returns the absolute, symlink-resolved truss.project directory.
func CanonicalProjectDir(pjDir string) string {
	abs, err := filepath.Abs(pjDir)
	if err == nil {
		pjDir = abs
	}
	if real, err := filepath.EvalSymlinks(pjDir); err == nil {
		pjDir = real
	}
	return filepath.Clean(pjDir)
}
