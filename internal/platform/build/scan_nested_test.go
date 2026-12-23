package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScanIncludesSubdirectories 验证子目录里的能力调用也会被扫到。
//
// 之前的实现用 parser.ParseDir，只扫一层：把工具拆到 tools/ 的插件
// 会漏掉其中的 sdk.ReadFile（observed 证据不全）。
func TestScanIncludesSubdirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}

	main := `package main

import (
	"context"

	"github.com/TimeOoout/truss/sdk"
)

func main() {
	_, _ = sdk.ReadFile(context.Background(), "x")
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}

	nested := `package tools

import (
	"context"

	"github.com/TimeOoout/truss/sdk"
)

func Save(ctx context.Context) error {
	return sdk.WriteFile(ctx, "x", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "tools", "save.go"), []byte(nested), 0o644); err != nil {
		t.Fatal(err)
	}

	caps, err := ScanCapabilities(dir)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	got := strings.Join(caps, ",")
	if got != "fs.read,fs.write" {
		t.Fatalf("应扫到子目录里的 fs.write，实际 %q", got)
	}
}
