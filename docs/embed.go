// Package docs 内嵌 docs/ 下的 Markdown，供 `truss docs` / `truss explain` 与 MCP resources 按需读取。
//
// 本文件（embed.go）：go:embed *.md；不改变文档内容，仓库内文档仍是唯一事实源。
//
// truss: v2.5.1-alpha
package docs

import "embed"

// FS 是 docs/*.md 的只读内嵌文件系统（根目录为 docs/）。
//
//go:embed *.md
var FS embed.FS
