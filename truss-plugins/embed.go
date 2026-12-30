// Package firstparty 内嵌仓库内第一方 Python 插件源码，供单 exe 的 `plugin install --builtin` 离线打包安装。
//
// 本文件（embed.go）：go:embed 内嵌 bundle 的 plugin.json 与顶层 .py；不包含 __pycache__/脚本子目录。
// site-workflow 只用于本仓库文档站构建（Pages/CONTRIBUTING），不再随 exe 内嵌；需要时从源码
// 目录 `truss build --target=python` 后安装，或作为项目插件单独分发。
//
// truss: v2.5.1-alpha
package firstparty

import "embed"

// FS 是内嵌的第一方插件源码（目录名 timeooout-*）。
//
//go:embed timeooout-dev-workflow/plugin.json timeooout-dev-workflow/*.py timeooout-cr-ledger/plugin.json timeooout-cr-ledger/*.py
var FS embed.FS
