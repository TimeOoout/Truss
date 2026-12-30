package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const scanSrc = `package main

import (
	"context"

	"github.com/TimeOoout/truss/sdk"
)

func main() {
	_, _ = sdk.ReadFile(context.Background(), "a.txt")
	_ = sdk.WriteFile(context.Background(), "b.txt", []byte("x"))
	_, _ = sdk.DataDir(context.Background())
}
`

// TestScanCapabilities 验证从源码里扫出实际用到的能力（CR-067）。
func TestScanCapabilities(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(scanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	// 测试文件不应被扫描。
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"),
		[]byte("package main\n\nimport \"github.com/TimeOoout/truss/sdk\"\n\nvar _ = sdk.WriteFile\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	caps, err := ScanCapabilities(dir)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	got := strings.Join(caps, ",")
	if got != "fs.read,fs.write" {
		t.Fatalf("能力应为 fs.read,fs.write，实际 %q", got)
	}
}

// TestScanCapabilitiesAlias 验证导入别名也能识别。
func TestScanCapabilitiesAlias(t *testing.T) {
	dir := t.TempDir()
	src := `package main

import (
	"context"

	truss "github.com/TimeOoout/truss/sdk"
)

func main() {
	_ = truss.WriteFile(context.Background(), "b.txt", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	caps, err := ScanCapabilities(dir)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(caps) != 1 || caps[0] != "fs.write" {
		t.Fatalf("应只扫出 fs.write，实际 %v", caps)
	}
}

// TestScanCapabilitiesEmpty 验证没有能力调用时返回空切片而不是 nil。
func TestScanCapabilitiesEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	caps, err := ScanCapabilities(dir)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if caps == nil {
		t.Fatal("扫描成功时应返回非 nil（空切片），以区分\"没扫描\"")
	}
}

// TestScanPluginRefsUsesPluginArgument 验证 sdk.Call(ctx, "target", ...) 读取第二个参数。
func TestScanPluginRefsUsesPluginArgument(t *testing.T) {
	dir := t.TempDir()
	src := `package main

import (
	"context"

	"github.com/TimeOoout/truss/sdk"
)

func main() {
	_, _ = sdk.Call(context.Background(), "storage-core", "Read", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ScanPluginRefs(dir)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(refs) != 1 || refs[0] != "storage-core" {
		t.Fatalf("pluginRefs 应只含 storage-core，实际 %v", refs)
	}
}
