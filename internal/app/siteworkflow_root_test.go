package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// CR-211 回归：site-workflow 在 cwd 不在仓库时优先使用宿主注入的 TRUSS_PROJECT_ROOT。
func TestSiteWorkflowFindRootUsesProjectRootEnv(t *testing.T) {
	py, pre, err := runtime.PythonCommand()
	if err != nil {
		t.Skipf("没有可用 Python: %v", err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(repo, "truss-plugins", "timeooout-site-workflow", "plugin.py")
	projectRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectRoot, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	callRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(callRoot, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	code := `import importlib.util, sys
spec = importlib.util.spec_from_file_location("site_plugin", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
print(m.find_root())
print(m.find_root(sys.argv[2]))`
	args := append(append([]string{}, pre...), "-c", code, plugin, callRoot)
	cmd := exec.Command(py, args...)
	cmd.Dir = t.TempDir() // 故意不在仓库里
	cmd.Env = append(os.Environ(),
		"TRUSS_PROJECT_ROOT="+projectRoot,
		"TRUSS_TEST_CALL_ROOT="+callRoot,
		"PYTHONPATH="+filepath.Join(repo, "sdk", "python"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("运行 site-workflow plugin.py 失败: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 || filepath.Clean(strings.TrimSpace(lines[0])) != filepath.Clean(projectRoot) || filepath.Clean(strings.TrimSpace(lines[1])) != filepath.Clean(callRoot) {
		t.Fatalf("find_root 输出 = %q, want env %q and call %q", out, projectRoot, callRoot)
	}
}
