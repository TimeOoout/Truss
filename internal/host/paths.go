// 本文件（paths.go）：Host 项目根/ID 的规范化纯函数（token、round、run 路径共用）。
//
// truss: v2.5.8-alpha

package host

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
)

// CanonicalProjectDir 返回 truss.project 目录的绝对、解析 symlink 后路径。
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

// ProjectIDFor 是 dataDir/projects/<id> 的项目 ID（canonical truss.project 路径的前 16 hex）。
func ProjectIDFor(pjDir string) string {
	sum := sha256.Sum256([]byte(CanonicalProjectDir(pjDir)))
	return hex.EncodeToString(sum[:8])
}

// CanonicalProjectRoot resolves a caller-supplied dir against Host cwd,
// then canonicalizes truss.project and returns its root.
func CanonicalProjectRoot(dir string) (root, pjDir string, err error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	pjDir, err = project.FindProjectRoot(dir)
	if err != nil {
		return "", "", err
	}
	pjDir = CanonicalProjectDir(pjDir)
	return filepath.Dir(pjDir), pjDir, nil
}

// ProjectRootFromTokenDir maps an HTTP project directory/token target to a canonical project root.
func ProjectRootFromTokenDir(dir string) string {
	dir = filepath.Clean(dir)
	if filepath.Base(dir) == project.DirName {
		dir = filepath.Dir(dir)
	}
	return CanonicalProjectDir(dir)
}
