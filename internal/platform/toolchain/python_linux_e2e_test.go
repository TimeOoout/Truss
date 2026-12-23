package toolchain

import (
	"archive/zip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestLinuxPythonArchiveReal 是 Linux Python 归档的真实 E2E：下载固定归档 → 解压 → venv → pip 装本地 wheel。
// 需要网络和 Linux 可执行环境，由 CI 的 ubuntu job 显式设置 TRUSS_TEST_LINUX_PYTHON=1 触发。
func TestLinuxPythonArchiveReal(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("TRUSS_TEST_LINUX_PYTHON") != "1" {
		t.Skip("需要 Linux + TRUSS_TEST_LINUX_PYTHON=1")
	}
	a, err := PythonPinned("linux", runtime.GOARCH)
	if err != nil {
		t.Fatalf("PythonPinned: %v", err)
	}
	root := t.TempDir()
	bin, err := EnsurePython(context.Background(), root, a, nil)
	if err != nil {
		t.Fatalf("EnsurePython (%s): %v", a.Name, err)
	}
	run := func(name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	if out := run(bin, "--version"); !strings.Contains(out, PinnedPythonVersion) {
		t.Fatalf("Python version = %q, want %s", out, PinnedPythonVersion)
	}
	if out := run(bin, "-m", "pip", "--version"); !strings.Contains(strings.ToLower(out), "pip ") {
		t.Fatalf("pip 不可用: %s", out)
	}

	venv := filepath.Join(root, "venv")
	run(bin, "-m", "venv", "--without-pip", venv)
	vpy := filepath.Join(venv, "bin", "python")

	// 手工构造最小 wheel（含 dist-info/RECORD），验证 venv 安装本地依赖不依赖网络。
	wheel := filepath.Join(root, "demo_pkg-1.0.0-py3-none-any.whl")
	zw, err := os.Create(wheel)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(zw)
	for name, body := range map[string]string{
		"demo_pkg/__init__.py":              `VALUE = "linux-wheel-ok"` + "\n",
		"demo_pkg-1.0.0.dist-info/METADATA": "Metadata-Version: 2.1\nName: demo-pkg\nVersion: 1.0.0\n",
		"demo_pkg-1.0.0.dist-info/WHEEL":    "Wheel-Version: 1.0\nGenerator: handmade\nRoot-Is-Purelib: true\nTag: py3-none-any\n",
		"demo_pkg-1.0.0.dist-info/RECORD":   "demo_pkg/__init__.py,,\ndemo_pkg-1.0.0.dist-info/METADATA,,\ndemo_pkg-1.0.0.dist-info/WHEEL,,\ndemo_pkg-1.0.0.dist-info/RECORD,,\n",
	} {
		w, werr := z.Create(name)
		if werr != nil {
			t.Fatal(werr)
		}
		if _, werr := w.Write([]byte(body)); werr != nil {
			t.Fatal(werr)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	req := filepath.Join(root, "requirements.txt")
	if err := os.WriteFile(req, []byte(wheel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(bin, "-m", "pip", "--python", vpy, "install", "--disable-pip-version-check", "--no-input", "--no-index", "-r", req)
	if out := strings.TrimSpace(run(vpy, "-c", "import demo_pkg; print(demo_pkg.VALUE)")); out != "linux-wheel-ok" {
		t.Fatalf("Linux venv import = %q", out)
	}
}
