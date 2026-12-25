// 本文件（devworkflow_root_test.go）：CR-211 同类回归——dev-workflow 在宿主 dataDir
// 位于仓库外时优先使用 TRUSS_PROJECT_ROOT（插件进程 cwd 在 <dataDir>/.plugin 下）。
//
// truss: v2.7.0-beta

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/runtime"
)

func TestDevWorkflowFindRootUsesProjectRootEnv(t *testing.T) {
	py, pre, err := runtime.PythonCommand()
	if err != nil {
		t.Skipf("没有可用 Python: %v", err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(repo, "truss-plugins", "timeooout-dev-workflow", "plugin.py")
	projectRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectRoot, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	callRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(callRoot, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	code := `import importlib.util, sys
spec = importlib.util.spec_from_file_location("dev_workflow_plugin", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
print(m.find_root())
print(m.find_root(sys.argv[2]))
print(m._project_root({"projectRoot": sys.argv[2]}))`
	args := append(append([]string{}, pre...), "-c", code, plugin, callRoot)
	cmd := exec.Command(py, args...)
	cmd.Dir = t.TempDir() // 故意不在仓库里，模拟 dataDir 在仓库外的插件进程 cwd
	cmd.Env = append(os.Environ(),
		"TRUSS_PROJECT_ROOT="+projectRoot,
		"PYTHONPATH="+filepath.Join(repo, "sdk", "python"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("运行 dev-workflow plugin.py 失败: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 || filepath.Clean(strings.TrimSpace(lines[0])) != filepath.Clean(projectRoot) ||
		filepath.Clean(strings.TrimSpace(lines[1])) != filepath.Clean(callRoot) ||
		filepath.Clean(strings.TrimSpace(lines[2])) != filepath.Clean(callRoot) {
		t.Fatalf("find_root 输出 = %q, want env %q and per-call %q", out, projectRoot, callRoot)
	}
}
