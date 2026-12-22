// 本文件（host_adapter.go）：app 对 internal/host 路径纯函数的兼容薄入口。
//
// truss: v2.5.8-alpha
package app

import "github.com/TimeOoout/truss/internal/host"

func canonicalProjectDir(pjDir string) string { return host.CanonicalProjectDir(pjDir) }

func projectIDFor(pjDir string) string { return host.ProjectIDFor(pjDir) }

func canonicalProjectRoot(dir string) (root, pjDir string, err error) {
	return host.CanonicalProjectRoot(dir)
}

func projectRootFromTokenDir(dir string) string { return host.ProjectRootFromTokenDir(dir) }
