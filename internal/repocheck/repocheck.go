// 本文件（repocheck.go）：仓库自证检查的包声明。
//
// 技术路线：真正的检查都在 repocheck_test.go 里，作为 `go test` 的机器门禁运行；
// 本文件只让这个目录成为一个可编译的 Go 包（否则 `go build ./...` 会报 no non-test files）。
//
// truss: v2.0.0-alpha

// Package repocheck 只包含仓库自证测试（文件头、文档版本、依赖方向）。
package repocheck
