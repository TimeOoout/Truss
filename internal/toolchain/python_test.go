// 本文件（python_test.go）：Python 归档钉版本与托管下载（本地假服务）测试。
//
// truss: v2.1.0-alpha
package toolchain

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPythonPinned(t *testing.T) {
	a, err := PythonPinned("windows", "amd64")
	if err != nil || a.SHA256 == "" || a.Version != PinnedPythonVersion {
		t.Fatalf("windows/amd64 Python 应已内置: %+v %v", a, err)
	}
	if _, err := PythonPinned("linux", "amd64"); !errors.Is(err, ErrNotPinned) {
		t.Fatalf("未收录平台应 ErrNotPinned: %v", err)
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
