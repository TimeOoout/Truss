// 本文件（capability_open_test.go）：wasm 句柄式 fs.open 的宿主入口仍走 capability.Host 校验与审计。
package httpapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

func TestOpenFileForPluginUsesHostPolicyAndAudit(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "a", Version: "1.0.0", Mode: manifest.ModeWasm,
		Capabilities: manifest.Capabilities{Requires: []string{"fs.read"}},
	}}
	host := capability.NewHost(capability.NewPolicy([]*manifest.Manifest{m}),
		func(string) (string, error) { return root, nil })
	type audit struct {
		event string
		cap   string
		path  string
	}
	var logs []audit
	deps := CapabilityDeps{
		Host: host,
		Log: func(event string, fields map[string]any) {
			logs = append(logs, audit{event: event, cap: fields["cap"].(string), path: fields["path"].(string)})
		},
	}

	f, err := deps.OpenFileForPlugin("a", "x.txt", "r")
	if err != nil {
		t.Fatalf("声明 fs.read 的插件应能打开: %v", err)
	}
	buf := make([]byte, 5)
	n, err := f.ReadAt(buf, 0)
	if err != nil || string(buf[:n]) != "hello" {
		t.Fatalf("句柄读失败: n=%d %q %v", n, buf[:n], err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := deps.OpenFileForPlugin("b", "x.txt", "r"); err == nil {
		t.Fatal("未声明 fs.read 的插件应被 capability.Host 拒绝")
	}
	if _, err := deps.OpenFileForPlugin("a", "x.txt", "w"); err == nil {
		t.Fatal("非只读 mode 应被拒绝")
	}
	foundCall, foundDenied := false, false
	for _, l := range logs {
		if l.event == "capability.call" && l.cap == "fs.open" && l.path == "x.txt" {
			foundCall = true
		}
		if l.event == "capability.denied" && l.cap == "fs.open" {
			foundDenied = true
		}
	}
	if !foundCall || !foundDenied {
		t.Fatalf("fs.open 审计不完整: %+v", logs)
	}
}
