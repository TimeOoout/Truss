// Package firstparty 内嵌仓库内第一方 Python 插件源码，供单 exe 的 `plugin install --builtin` 离线打包安装。
//
// 本文件（embed.go）：go:embed timeooout-* 的 plugin.json 与顶层 .py；不包含 __pycache__/脚本子目录。
//
// truss: v2.5.1-alpha
package firstparty

import "embed"

// FS 是内嵌的第一方插件源码（目录名 timeooout-*）。
//
//go:embed timeooout-*/plugin.json timeooout-*/*.py
var FS embed.FS
