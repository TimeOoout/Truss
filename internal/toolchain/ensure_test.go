package toolchain

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// TestExtractRejectsTraversal 验证 zip 路径穿越被拒绝。
func TestExtractRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	_ = f.Close()

	if err := extract(zipPath, filepath.Join(dir, "out")); err == nil {
		t.Fatal("路径穿越应被拒绝")
	}
}

// TestExtractWritesFiles 验证正常解压。
func TestExtractWritesFiles(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "go.zip")

	f, _ := os.Create(zipPath)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("go/bin/go")
	_, _ = w.Write([]byte("binary"))
	_ = zw.Close()
	_ = f.Close()

	dest := filepath.Join(dir, "out")
	if err := extract(zipPath, dest); err != nil {
		t.Fatalf("extract 失败: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "go", "bin", "go"))
	if err != nil || string(got) != "binary" {
		t.Fatalf("解压内容不对: %q %v", got, err)
	}
}
