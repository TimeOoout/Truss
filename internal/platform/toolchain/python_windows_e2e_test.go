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

// TestWindowsPythonArchiveReal 验证 Windows 默认托管归档自带 pip/venv，且 venv 可用 pip --python 安装依赖。
// 需要网络和 Windows，由本地或 CI 显式设置 TRUSS_TEST_WINDOWS_PYTHON=1 触发。
func TestWindowsPythonArchiveReal(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("TRUSS_TEST_WINDOWS_PYTHON") != "1" {
		t.Skip("需要 Windows + TRUSS_TEST_WINDOWS_PYTHON=1")
	}
	a, err := PythonPinned("windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	py, err := EnsurePython(context.Background(), root, a, nil)
	if err != nil {
		t.Fatalf("EnsurePython: %v", err)
	}
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	if out := run(py, "--version"); !strings.Contains(out, PinnedPythonVersion) {
		t.Fatalf("version = %q", out)
	}
	if out := run(py, "-m", "pip", "--version"); !strings.Contains(strings.ToLower(out), "pip ") {
		t.Fatalf("pip 不可用: %s", out)
	}
	venv := filepath.Join(root, "venv")
	run(py, "-m", "venv", "--without-pip", venv)
	vpy := filepath.Join(venv, "Scripts", "python.exe")
	if _, err := os.Stat(vpy); err != nil {
		t.Fatalf("venv python 不存在: %v", err)
	}
	wheel := filepath.Join(root, "demo_pkg-1.0.0-py3-none-any.whl")
	zw, err := os.Create(wheel)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(zw)
	for name, body := range map[string]string{
		"demo_pkg/__init__.py":              `VALUE = "windows-wheel-ok"` + "\n",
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
	run(py, "-m", "pip", "--python", vpy, "install", "--disable-pip-version-check", "--no-input", "--no-index", wheel)
	if out := strings.TrimSpace(run(vpy, "-c", "import demo_pkg; print(demo_pkg.VALUE)")); out != "windows-wheel-ok" {
		t.Fatalf("venv import = %q", out)
	}
}
