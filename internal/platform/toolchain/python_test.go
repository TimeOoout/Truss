// 本文件（python_test.go）：Python 归档钉版本与托管下载（本地假服务）测试。
//
// truss: v2.1.0-alpha
package toolchain

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPythonPinned(t *testing.T) {
	a, err := PythonPinned("windows", "amd64")
	if err != nil || a.SHA256 == "" || a.Version != PinnedPythonVersion {
		t.Fatalf("windows/amd64 Python 应已内置: %+v %v", a, err)
	}
	if !strings.HasSuffix(a.Name, "-pc-windows-msvc-install_only.tar.gz") {
		t.Fatalf("windows/amd64 应使用带 pip/venv 的 standalone 归档: %+v", a)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		la, lerr := PythonPinned("linux", arch)
		if lerr != nil || la.SHA256 == "" || la.Name == "" || la.Name[len(la.Name)-7:] != ".tar.gz" {
			t.Fatalf("linux/%s Python 应已内置 standalone tar.gz: %+v %v", arch, la, lerr)
		}
	}
	if _, err := PythonPinned("windows", "arm64"); !errors.Is(err, ErrNotPinned) {
		t.Fatalf("未收录平台应 ErrNotPinned: %v", err)
	}
}

func TestEnsurePythonLinuxTarLayout(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		data string
	}{
		{"python/bin/python3", "fake-linux-python"},
		{"python/lib/site.py", "site"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(raw) }))
	defer srv.Close()
	root := t.TempDir()
	a := PythonArchive{Version: "3.12.10-linux-test", GOOS: "linux", GOARCH: "amd64", Name: "python-test.tar.gz", URLs: []string{srv.URL}, SHA256: hex.EncodeToString(sum[:])}
	bin, err := EnsurePython(context.Background(), root, a, srv.Client())
	if err != nil {
		t.Fatalf("EnsurePython linux tar: %v", err)
	}
	rawPy, err := os.ReadFile(bin)
	if err != nil || string(rawPy) != "fake-linux-python" {
		t.Fatalf("Linux Python binary 布局不对: %s %v", bin, err)
	}
	if _, err := os.Stat(filepath.Join(root, "python", a.Version, "lib", "site.py")); err != nil {
		t.Fatalf("顶层 python/ 应归一到版本目录: %v", err)
	}
}

func TestEnsurePythonDownloadsAndVerifies(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create("python.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte("fake-python"))
	_ = zw.Close()
	zipBytes := buf.Bytes()
	sum := sha256.Sum256(zipBytes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(zipBytes) }))
	defer srv.Close()
	root := t.TempDir()
	a := PythonArchive{Version: "3.12.10-test", GOOS: "windows", GOARCH: "amd64", URLs: []string{srv.URL}, SHA256: hex.EncodeToString(sum[:])}
	bin, err := EnsurePython(context.Background(), root, a, srv.Client())
	if err != nil {
		t.Fatalf("EnsurePython: %v", err)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("Python 解释器未落盘: %v", err)
	}
	// 无哈希的归档必须拒绝下载（错误来源/去重）。
	if _, err := EnsurePython(context.Background(), t.TempDir(), PythonArchive{Version: "x"}, nil); !errors.Is(err, ErrNotPinned) {
		t.Fatalf("空哈希应 ErrNotPinned: %v", err)
	}
	// 已有可执行文件时离线直接返回（filepath 对外可见）。
	if got := pythonBinary(root, a.Version, a.GOOS); filepath.Clean(got) != filepath.Clean(bin) {
		t.Fatalf("PythonBinary 不一致: %s vs %s", got, bin)
	}
}
