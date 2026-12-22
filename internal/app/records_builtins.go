// 本文件（records_builtins.go）：recordsbuiltins 的 app 兼容薄入口。
//
// builtin 注册和 workflow 结果适配仍在 internal/app；解析/校验/索引实现已迁到
// internal/recordsbuiltins。
//
// truss: v2.5.8-alpha

package app

import "github.com/TimeOoout/truss/internal/recordsbuiltins"

// RunRecordsBuiltin invokes a standard record builtin for integration tests/other packages.
func RunRecordsBuiltin(name, projectRoot string) error {
	return recordsbuiltins.RunRecordsBuiltin(name, projectRoot)
}

// RunRecordsBuiltinWithDataDir invokes a records builtin with an explicit dataDir.
func RunRecordsBuiltinWithDataDir(name, projectRoot, dataDir string) error {
	return recordsbuiltins.RunRecordsBuiltinWithDataDir(name, projectRoot, dataDir)
}
