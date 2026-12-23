// 本文件（python_test.go）：pythonenv Python 解释器优先级（TRUSS_PYTHON > managed toolchain > …）测试。
//
// truss: v2.5.8-alpha
package pythonenv

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/toolchain"
)

func TestPythonInterpreterPriority(t *testing.T) {
	cfg := Config{ToolchainRoot: t.TempDir()}
	t.Setenv("TRUSS_PYTHON", "/explicit/python")
	if got, err := cfg.Interpreter(context.Background()); err != nil || got != "/explicit/python" {
		t.Fatalf("TRUSS_PYTHON 应最优先: %q %v", got, err)
	}
	t.Setenv("TRUSS_PYTHON", "")
	managed := toolchain.PythonBinary(cfg.ToolchainRoot, toolchain.PinnedPythonVersion)
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := cfg.Interpreter(context.Background()); err != nil || got != managed {
		t.Fatalf("托管 toolchain 应优先于 PATH/下载: %q %v", got, err)
	}
}
