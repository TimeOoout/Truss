// 本文件（wasm_test.go）：wasip1 wasm 运行时的端到端测试（真实编译 Go SDK 插件 + wazero）。
//
// truss: v2.1.0-alpha
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func TestWasmRuntimeEcho(t *testing.T) {
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goBin += ".exe"
	}
	if _, err := os.Stat(goBin); err != nil {
		t.Skipf("找不到 Go 工具链: %v", err)
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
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
		{Name: "Slow", Run: func(_ context.Context, _ []byte) ([]byte, error) {
			x := 0
			for i := 0; i < 30_000_000; i++ {
				x += i % 7
			}
			_ = x
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "Spin", Run: func(_ context.Context, _ []byte) ([]byte, error) {
			for {
			}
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

	// CR-143：正常并发调用要排队（不是 TryLock 直接拒绝）。
	start := time.Now()
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, cerr := w.Call(ctx, "Slow", json.RawMessage(`{}`))
			errCh <- cerr
		}()
	}
	wg.Wait()
	close(errCh)
	for cerr := range errCh {
		if cerr != nil {
			t.Fatalf("正常并发调用应排队成功: %v", cerr)
		}
	}
	_ = start

	// CR-119：同调用栈里的能力回调重入应被识别并立刻报错，而不是死锁。
	oldCap := w.cfg.Capability
	w.cfg.Capability = func(callCtx context.Context, capName string, args map[string]string) (any, error) {
		if capName == "bus.publish" {
			if _, rerr := w.Call(callCtx, "Echo", json.RawMessage(`{}`)); rerr != nil {
				return nil, rerr
			}
			return nil, nil
		}
		return oldCap(callCtx, capName, args)
	}
	if _, rerr := w.Call(ctx, "Pub", json.RawMessage(`{}`)); rerr == nil || !strings.Contains(rerr.Error(), "重入") {
		t.Fatalf("重入调用应立刻被拒: %v", rerr)
	}
	w.cfg.Capability = oldCap

	// CR-120：死循环工具超时后应在超时附近返回、实例失效，而非等 5 秒。
	w.cfg.CallTimeout = 200 * time.Millisecond
	start = time.Now()
	_, serr := w.Call(ctx, "Spin", json.RawMessage(`{}`))
	if !errors.Is(serr, ErrTimeout) {
		t.Fatalf("Spin 应返回 ErrTimeout: %v", serr)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Spin 超时返回过慢: %v", elapsed)
	}
	if _, cerr := w.Call(ctx, "Echo", json.RawMessage(`{}`)); !errors.Is(cerr, ErrNotRestartable) {
		t.Fatalf("超时后实例应失效: %v", cerr)
	}
}

func TestWritePipeTimeout(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := writePipe(ctx, w, []byte("x")); err == nil {
		t.Fatal("无读方的 writePipe 应超时")
	}
	if time.Since(start) > time.Second {
		t.Fatal("writePipe 超时未生效")
	}
	_ = w.Close()
}
