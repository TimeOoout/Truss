// 本文件（builtins.go）：recordsbuiltins 的 builtin 注册表与测试/外部调用入口。
//
// truss: v2.7.11-alpha

package recordsbuiltins

import (
	"context"
	"fmt"

	"github.com/TimeOoout/truss/twc/workflow"
)

// Builtins returns the record-only workflow builtins owned by this package.
func Builtins() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{
		"records-validate": runRecordsValidate,
		"index-build":      runIndexBuild,
		"index-check":      runIndexCheck,
		"cr-result":        runCRResult,
		"cr":               runCRRecord,
		"cr-fix":           runCRFixRecord,
	}
}

// RunRecordsBuiltin invokes a standard record builtin for integration tests/other packages.
func RunRecordsBuiltin(name, projectRoot string) error {
	return RunRecordsBuiltinWithDataDir(name, projectRoot, "")
}

// RunRecordsBuiltinWithDataDir invokes a records builtin with an explicit dataDir.
// records-validate uses it to validate RoundJournal instead of silently skipping journal checks.
func RunRecordsBuiltinWithDataDir(name, projectRoot, dataDir string) error {
	fn := Builtins()[name]
	if fn == nil {
		return fmt.Errorf("unknown builtin %q", name)
	}
	_, err := fn(context.Background(), workflow.Env{ProjectRoot: projectRoot, DataDir: dataDir})
	return err
}
