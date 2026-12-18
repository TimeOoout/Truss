// 本文件（wasm_test.go）：wasip1 wasm 运行时的端到端测试（真实编译 Go SDK 插件 + wazero）。
//
// truss: v2.1.0-alpha
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
)

func TestWasmRuntimeEcho(t *testing.T) {
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goBin += ".exe"
	}
	if _, err := os.Stat(goBin); err != nil {
		t.Skipf("找不到 Go 工具链: %v", err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod := "module wasmtest\n\ngo 1.27\n\nrequire github.com/TimeOoout/truss v0.0.0\n\nreplace github.com/TimeOoout/truss => " + filepath.ToSlash(repo) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package main

import (
	"context"
	"encoding/json"

	"github.com/TimeOoout/truss/sdk"
)

var lastEvent string

func main() {
	sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{
		{Name: "Echo", Run: func(_ context.Context, in []byte) ([]byte, error) {
			var v any
			_ = json.Unmarshal(in, &v)
			return json.Marshal(map[string]any{"echo": v})
		}},
		{Name: "Read", Run: func(ctx context.Context, _ []byte) ([]byte, error) {
			b, err := sdk.ReadFile(ctx, "plugin:data/x")
			if err != nil {
				return nil, err
			}
			return json.Marshal(map[string]string{"text": string(b)})
		}},
		{Name: "Save", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			if err := sdk.WriteFile(ctx, "plugin:data/out", in); err != nil {
				return nil, err
			}
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "Relay", Run: func(ctx context.Context, _ []byte) ([]byte, error) {
			return sdk.Call(ctx, "other", "T", []byte("{\"a\":1}"))
		}},
		{Name: "Sub", Run: func(ctx context.Context, _ []byte) ([]byte, error) {
			if err := sdk.Subscribe(ctx, "topic", func(_ context.Context, data []byte) error {
				lastEvent = string(data)
				return nil
			}); err != nil {
				return nil, err
			}
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "Pub", Run: func(ctx context.Context, _ []byte) ([]byte, error) {
			if err := sdk.Publish(ctx, "topic", []byte("{\"x\":1}")); err != nil {
				return nil, err
			}
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "Last", Run: func(_ context.Context, _ []byte) ([]byte, error) {
			return []byte(lastEvent), nil
		}},
	}})
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(dir, "plugin.wasm")
	cmd := exec.Command(goBin, "build", "-trimpath", "-buildvcs=false", "-o", artifact, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("编译 wasm 插件失败: %v\n%s", err, out)
	}
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "wasm-echo", Version: "1.0.0", Mode: manifest.ModeWasm,
		Runtime: manifest.Runtime{Entry: "plugin.wasm"},
	}}
	var capCalls []string
	w, err := NewWasmFromManifest(m, WasmConfig{WorkDir: dir, Capability: func(_ context.Context, capName string, args map[string]string) (any, error) {
		rec := capName + " " + args["path"]
		if capName == "plugin.call" {
			rec = capName + " " + args["target"] + " " + args["tool"]
		}
		if capName == "bus.subscribe" || capName == "bus.publish" {
			rec = capName + " " + args["topic"]
		}
		capCalls = append(capCalls, rec)
		if capName == "fs.read" {
			return "hello", nil
		}
		if capName == "plugin.call" {
			return map[string]any{"ok": true}, nil
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := w.Start(ctx); err != nil {
		t.Fatalf("Wasm Start: %v", err)
	}
	defer func() { _ = w.Stop(ctx) }()
	out, err := w.Call(ctx, "Echo", json.RawMessage(`{"x":1}`))
	if err != nil {
		t.Fatalf("Wasm Call: %v", err)
	}
	if !strings.Contains(string(out), `"echo"`) || !strings.Contains(string(out), `"x"`) {
		t.Fatalf("wasm 返回不对: %s", out)
	}
	out, err = w.Call(ctx, "Read", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(out), "hello") {
		t.Fatalf("wasm ReadFile 能力桥失败: %s %v", out, err)
	}
	if _, err := w.Call(ctx, "Save", json.RawMessage(`{"v":1}`)); err != nil {
		t.Fatalf("wasm WriteFile 能力桥失败: %v", err)
	}
	relay, err := w.Call(ctx, "Relay", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(relay), `"ok"`) {
		t.Fatalf("wasm plugin.call 能力桥失败: %s %v", relay, err)
	}
	if _, err := w.Call(ctx, "Sub", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("wasm Subscribe 失败: %v", err)
	}
	if _, err := w.Call(ctx, "Pub", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("wasm Publish 失败: %v", err)
	}
	delivered, err := w.Call(ctx, "__truss_event", json.RawMessage(`{"topic":"topic","data":{"x":1}}`))
	if err != nil || !strings.Contains(string(delivered), "delivered") {
		t.Fatalf("wasm __truss_event 投递失败: %s %v", delivered, err)
	}
	last, err := w.Call(ctx, "Last", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(last), `"x":1`) {
		t.Fatalf("wasm 事件 handler 未收到数据: %s %v", last, err)
	}
	joined := strings.Join(capCalls, "|")
	for _, want := range []string{"fs.read plugin:data/x", "fs.write plugin:data/out", "plugin.call other", "bus.subscribe topic", "bus.publish topic"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("能力桥调用记录缺 %q: %s", want, joined)
		}
	}
}
