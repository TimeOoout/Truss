package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/runtime"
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
	code := `import importlib.util, sys
spec = importlib.util.spec_from_file_location("site_plugin", sys.argv[1])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
print(m.find_root())`
	args := append(append([]string{}, pre...), "-c", code, plugin)
	cmd := exec.Command(py, args...)
	cmd.Dir = t.TempDir() // 故意不在仓库里
	cmd.Env = append(os.Environ(),
		"TRUSS_PROJECT_ROOT="+projectRoot,
		"PYTHONPATH="+filepath.Join(repo, "sdk", "python"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("运行 site-workflow plugin.py 失败: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); filepath.Clean(got) != filepath.Clean(projectRoot) {
		t.Fatalf("find_root = %q, want TRUSS_PROJECT_ROOT %q", got, projectRoot)
	}
}
