// 本文件（wasm_fs_test.go）：WASI 句柄式 FS / 资源配额的真 wasm（wazero）E2E 测试。
package runtime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

const wasmFSPluginSource = `package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TimeOoout/truss/sdk"
)

func args(in []byte) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(in, &m)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func number(m map[string]any, key string) int64 {
	f, _ := m[key].(float64)
	return int64(f)
}

func text(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func handle(m map[string]any) sdk.FileHandle {
	return sdk.FileHandle(uint64(number(m, "handle")))
}

func main() {
	sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{
		{Name: "Open", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			a := args(in)
			h, err := sdk.OpenFile(ctx, text(a, "path"), text(a, "mode"))
			if err != nil {
				return nil, err
			}
			return json.Marshal(map[string]any{"handle": uint64(h)})
		}},
		{Name: "Read", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			a := args(in)
			data, eof, err := handle(a).ReadAt(ctx, number(a, "offset"), int(number(a, "limit")))
			if err != nil {
				return nil, err
			}
			return json.Marshal(map[string]any{
				"data": base64.StdEncoding.EncodeToString(data),
				"eof":  eof,
			})
		}},
		{Name: "Close", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			if err := handle(args(in)).Close(ctx); err != nil {
				return nil, err
			}
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "ReadAll", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			h := handle(args(in))
			var off int64
			chunks := 0
			for {
				data, eof, err := h.ReadAt(ctx, off, 64*1024)
				if err != nil {
					return nil, err
				}
				off += int64(len(data))
				chunks++
				if eof {
					break
				}
				if len(data) == 0 {
					return nil, errors.New("empty chunk without eof")
				}
				if chunks > 1_000_000 {
					return nil, fmt.Errorf("too many chunks")
				}
			}
			return json.Marshal(map[string]any{"size": off, "chunks": chunks})
		}},
		{Name: "LegacyRead", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			b, err := sdk.ReadFile(ctx, text(args(in), "path"))
			if err != nil {
				return nil, err
			}
			return json.Marshal(map[string]any{"data": base64.StdEncoding.EncodeToString(b)})
		}},
		{Name: "LegacyWrite", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			a := args(in)
			b, err := base64.StdEncoding.DecodeString(text(a, "data"))
			if err != nil {
				return nil, err
			}
			if err := sdk.WriteFile(ctx, text(a, "path"), b); err != nil {
				return nil, err
			}
			return []byte("{\"ok\":true}"), nil
		}},
		{Name: "Spin", Run: func(context.Context, []byte) ([]byte, error) {
			for {
			}
		}},
		{Name: "Panic", Run: func(context.Context, []byte) ([]byte, error) {
			panic("boom")
		}},
	}})
}
`

func buildWasmFSPlugin(t *testing.T) string {
	t.Helper()
	goBin := filepath.Join(goruntime.GOROOT(), "bin", "go")
	if goruntime.GOOS == "windows" {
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
	mod := "module wasmfstest\n\ngo 1.27\n\nrequire github.com/TimeOoout/truss v0.0.0\n\nreplace github.com/TimeOoout/truss => " + filepath.ToSlash(repo) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(wasmFSPluginSource), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(goBin, "build", "-trimpath", "-buildvcs=false", "-o", "plugin.wasm", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("编译 wasm FS 插件失败: %v\n%s", err, out)
	}
	return dir
}

type wasmAuditEntry struct {
	event  string
	cap    string
	path   string
	fields map[string]any
}

type wasmAuditLog struct {
	mu      sync.Mutex
	entries []wasmAuditEntry
}

func (l *wasmAuditLog) add(event string, fields map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	capName, _ := fields["cap"].(string)
	path, _ := fields["path"].(string)
	cp := make(map[string]any, len(fields))
	for k, v := range fields {
		cp[k] = v
	}
	l.entries = append(l.entries, wasmAuditEntry{event: event, cap: capName, path: path, fields: cp})
}

func (l *wasmAuditLog) has(event, capName, path string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		if e.event == event && e.cap == capName && e.path == path {
			return true
		}
	}
	return false
}

// fileTracker 记录 wasm 实例打开/关闭的 WasmFile 数（句柄清理的可观察证据）。
type fileTracker struct {
	mu     sync.Mutex
	opened int
	closed int
}

func (tr *fileTracker) wrap(f WasmFile) WasmFile {
	tr.mu.Lock()
	tr.opened++
	tr.mu.Unlock()
	return &trackedWasmFile{file: f, tracker: tr}
}

func (tr *fileTracker) counts() (opened, closed int) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return tr.opened, tr.closed
}

type trackedWasmFile struct {
	file    WasmFile
	tracker *fileTracker
}

func (f *trackedWasmFile) ReadAt(p []byte, off int64) (int, error) {
	return f.file.ReadAt(p, off)
}

func (f *trackedWasmFile) Close() error {
	err := f.file.Close()
	f.tracker.mu.Lock()
	f.tracker.closed++
	f.tracker.mu.Unlock()
	return err
}

type wasmFSEnv struct {
	t       *testing.T
	dir     string
	root    string
	host    *capability.Host
	deps    httpapi.CapabilityDeps
	logs    *wasmAuditLog
	tracker *fileTracker
}

func newWasmFSEnv(t *testing.T, dir string) *wasmFSEnv {
	t.Helper()
	root := t.TempDir()
	manifests := make([]*manifest.Manifest, 0, 2)
	for _, name := range []string{"fs-a", "fs-b"} {
		manifests = append(manifests, &manifest.Manifest{
			APIVersion: manifest.APIVersionV1,
			Declared: manifest.Declared{
				Name: name, Version: "1.0.0", Mode: manifest.ModeWasm,
				Capabilities: manifest.Capabilities{Requires: []string{"fs.read", "fs.write"}},
			},
		})
	}
	host := capability.NewHost(capability.NewPolicy(manifests), func(plugin string) (string, error) {
		if plugin != "fs-a" && plugin != "fs-b" {
			return "", fmt.Errorf("未知插件 %q", plugin)
		}
		return root, nil
	})
	logs := &wasmAuditLog{}
	tracker := &fileTracker{}
	env := &wasmFSEnv{
		t: t, dir: dir, root: root, host: host,
		deps: httpapi.CapabilityDeps{Host: host, Log: logs.add}, logs: logs, tracker: tracker,
	}
	return env
}

func (e *wasmFSEnv) writeFile(rel string, data []byte) {
	e.t.Helper()
	path := filepath.Join(e.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *wasmFSEnv) start(name string) *Wasm {
	e.t.Helper()
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: name, Version: "1.0.0", Mode: manifest.ModeWasm,
		Runtime:      manifest.Runtime{Entry: "plugin.wasm"},
		Capabilities: manifest.Capabilities{Requires: []string{"fs.read", "fs.write"}},
	}}
	cfg := WasmConfig{
		WorkDir:     e.dir,
		Audit:       e.logs.add,
		CallTimeout: 2 * time.Minute, // race 下大文件分块较慢，避免 30s 默认超时（B1）
		Capability: func(_ context.Context, capName string, args map[string]string) (any, error) {
			return e.deps.ExecForPlugin(name, capName, args)
		},
		OpenFile: func(_ context.Context, path, mode string) (WasmFile, error) {
			f, err := e.deps.OpenFileForPlugin(name, path, mode)
			if err != nil {
				return nil, err
			}
			return e.tracker.wrap(f), nil
		},
	}
	w, err := NewWasmFromManifest(m, cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := w.Start(context.Background()); err != nil {
		e.t.Fatalf("Wasm Start(%s): %v", name, err)
	}
	return w
}

func (e *wasmFSEnv) call(w *Wasm, tool string, args map[string]any) (map[string]any, error) {
	in, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	out, err := w.Call(context.Background(), tool, in)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, fmt.Errorf("工具 %s 返回不是 JSON 对象: %s: %w", tool, out, err)
	}
	return m, nil
}

func (e *wasmFSEnv) open(w *Wasm, path string) (uint64, error) {
	m, err := e.call(w, "Open", map[string]any{"path": path, "mode": "r"})
	if err != nil {
		return 0, err
	}
	f, _ := m["handle"].(float64)
	if f <= 0 {
		return 0, fmt.Errorf("Open 没有返回 handle: %v", m)
	}
	return uint64(f), nil
}

func (e *wasmFSEnv) mustOpen(w *Wasm, path string) uint64 {
	e.t.Helper()
	h, err := e.open(w, path)
	if err != nil {
		e.t.Fatalf("Open(%s): %v", path, err)
	}
	return h
}

func (e *wasmFSEnv) read(w *Wasm, h uint64, off int64, limit int) ([]byte, bool, error) {
	m, err := e.call(w, "Read", map[string]any{"handle": h, "offset": off, "limit": limit})
	if err != nil {
		return nil, false, err
	}
	s, _ := m["data"].(string)
	data, derr := base64.StdEncoding.DecodeString(s)
	if derr != nil {
		return nil, false, fmt.Errorf("Read 的 data 不是 base64: %w", derr)
	}
	eof, _ := m["eof"].(bool)
	return data, eof, nil
}

func handleCount(w *Wasm) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.handles)
}

// TestWasmRuntimeHandleFS 覆盖：分块+EOF、非法/关闭/别人的 handle、大小配额、超时/Stop/崩溃清理、
// 大文件分块不整文件进内存，以及旧 ReadFile/WriteFile 回归。
func TestWasmRuntimeHandleFS(t *testing.T) {
	dir := buildWasmFSPlugin(t)

	t.Run("chunk-eof-isolation-audit-legacy", func(t *testing.T) {
		env := newWasmFSEnv(t, dir)
		content := make([]byte, 10000)
		for i := range content {
			content[i] = byte(i % 251)
		}
		env.writeFile("data/big.bin", content)
		wa, wb := env.start("fs-a"), env.start("fs-b")
		defer func() { _ = wa.Stop(context.Background()) }()
		defer func() { _ = wb.Stop(context.Background()) }()

		h := env.mustOpen(wa, "data/big.bin")
		if _, _, err := env.read(wb, h, 0, 16); err == nil || !strings.Contains(err.Error(), "句柄") {
			t.Fatalf("别的插件实例使用 handle 应被拒绝: %v", err)
		}
		if _, _, err := env.read(wa, 999999, 0, 16); err == nil || !strings.Contains(err.Error(), "句柄") {
			t.Fatalf("伪造 handle 应被拒绝: %v", err)
		}
		if _, _, err := env.read(wa, h, 0, capability.MaxReadBytesPerCall+1); err == nil ||
			!strings.Contains(err.Error(), "单次读取") || !strings.Contains(err.Error(), "上限") {
			t.Fatalf("超过单次读取上限应明确报错: %v", err)
		}
		if _, _, err := env.read(wa, h, 0, 0); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Fatalf("limit=0 应被拒绝: %v", err)
		}
		if _, _, err := env.read(wa, h, -1, 16); err == nil || !strings.Contains(err.Error(), "offset") {
			t.Fatalf("负 offset 应被拒绝: %v", err)
		}

		var got []byte
		var off int64
		chunks := 0
		for {
			data, eof, err := env.read(wa, h, off, 4096)
			if err != nil {
				t.Fatalf("Read(offset=%d): %v", off, err)
			}
			chunks++
			got = append(got, data...)
			off += int64(len(data))
			if eof {
				break
			}
			if len(data) != 4096 {
				t.Fatalf("非 EOF 的块应读满 limit: %d", len(data))
			}
		}
		if !bytes.Equal(got, content) || chunks != 3 {
			t.Fatalf("分块结果/块数不对: len=%d chunks=%d", len(got), chunks)
		}
		if data, eof, err := env.read(wa, h, int64(len(content)), 16); err != nil || len(data) != 0 || !eof {
			t.Fatalf("末尾应空数据+EOF: data=%d eof=%v err=%v", len(data), eof, err)
		}

		if _, err := env.call(wa, "Close", map[string]any{"handle": h}); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if _, _, err := env.read(wa, h, 0, 16); err == nil || !strings.Contains(err.Error(), "已关闭") {
			t.Fatalf("已关闭 handle 再读应被拒绝: %v", err)
		}
		if _, err := env.call(wa, "Close", map[string]any{"handle": h}); err == nil ||
			!strings.Contains(err.Error(), "已关闭") {
			t.Fatalf("已关闭 handle 再关应被拒绝: %v", err)
		}

		payload := []byte("legacy-write-ok")
		if _, err := env.call(wa, "LegacyWrite", map[string]any{
			"path": "data/legacy.txt", "data": base64.StdEncoding.EncodeToString(payload),
		}); err != nil {
			t.Fatalf("旧 WriteFile 回归失败: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(env.root, "data", "legacy.txt")); err != nil || !bytes.Equal(b, payload) {
			t.Fatalf("旧 WriteFile 落盘不对: %q %v", b, err)
		}
		legacy, err := env.call(wa, "LegacyRead", map[string]any{"path": "data/legacy.txt"})
		if err != nil {
			t.Fatalf("旧 ReadFile 回归失败: %v", err)
		}
		if b, err := base64.StdEncoding.DecodeString(fmt.Sprint(legacy["data"])); err != nil || !bytes.Equal(b, payload) {
			t.Fatalf("旧 ReadFile 内容不对: %q err=%v", b, err)
		}

		if !env.logs.has("capability.call", "fs.open", "data/big.bin") {
			t.Fatal("缺少 fs.open 审计")
		}
		if !env.logs.has("capability.call", "fs.read", "data/big.bin") ||
			!env.logs.has("capability.call", "fs.close", "data/big.bin") {
			t.Fatal("缺少句柄 fs.read/fs.close 审计")
		}
		if !env.logs.has("capability.call", "fs.write", "data/legacy.txt") {
			t.Fatal("缺少旧 fs.write 审计")
		}
	})

	t.Run("handle-quota-and-clean-stop", func(t *testing.T) {
		env := newWasmFSEnv(t, dir)
		env.writeFile("x.bin", []byte("0123456789"))
		w := env.start("fs-a")

		handles := make([]uint64, 0, capability.MaxOpenHandlesPerPlugin)
		for i := 0; i < capability.MaxOpenHandlesPerPlugin; i++ {
			handles = append(handles, env.mustOpen(w, "x.bin"))
		}
		if _, err := env.open(w, "x.bin"); err == nil || !strings.Contains(err.Error(), "同时打开句柄数超过上限") {
			t.Fatalf("超过句柄配额应明确报错: %v", err)
		}
		if data, eof, err := env.read(w, handles[0], 0, 4); err != nil || string(data) != "0123" || eof {
			t.Fatalf("有效小读取失败: %q eof=%v err=%v", data, eof, err)
		}
		if _, err := env.call(w, "Close", map[string]any{"handle": handles[0]}); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if _, err := env.open(w, "x.bin"); err != nil {
			t.Fatalf("关闭一个 handle 后应能再打开: %v", err)
		}
		if err := w.Stop(context.Background()); err != nil {
			t.Fatalf("Stop: %v", err)
		}
		if n := handleCount(w); n != 0 {
			t.Fatalf("Stop 后仍有 %d 个 handle", n)
		}
		opened, closed := env.tracker.counts()
		if opened != capability.MaxOpenHandlesPerPlugin+1 || closed != opened {
			t.Fatalf("Stop 清理计数不对: opened=%d closed=%d", opened, closed)
		}
	})

	t.Run("cleanup-on-timeout", func(t *testing.T) {
		env := newWasmFSEnv(t, dir)
		env.writeFile("x.bin", []byte("x"))
		w := env.start("fs-a")
		defer func() { _ = w.Stop(context.Background()) }()
		_ = env.mustOpen(w, "x.bin")
		w.cfg.CallTimeout = 200 * time.Millisecond
		start := time.Now()
		_, err := w.Call(context.Background(), "Spin", []byte("{}"))
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("Spin 应返回 ErrTimeout: %v", err)
		}
		if time.Since(start) > 2*time.Second {
			t.Fatal("超时返回过慢")
		}
		if n := handleCount(w); n != 0 {
			t.Fatalf("超时后仍残留 %d 个 handle", n)
		}
		if opened, closed := env.tracker.counts(); opened != 1 || closed != 1 {
			t.Fatalf("超时清理计数不对: opened=%d closed=%d", opened, closed)
		}
		if err := os.Remove(filepath.Join(env.root, "x.bin")); err != nil {
			t.Fatalf("超时后文件仍未关闭: %v", err)
		}
	})

	t.Run("cleanup-on-instance-failure", func(t *testing.T) {
		env := newWasmFSEnv(t, dir)
		env.writeFile("x.bin", []byte("x"))
		w := env.start("fs-a")
		defer func() { _ = w.Stop(context.Background()) }()
		_ = env.mustOpen(w, "x.bin")
		if _, err := w.Call(context.Background(), "Panic", []byte("{}")); err == nil {
			t.Fatal("实例 panic 应返回错误")
		}
		if n := handleCount(w); n != 0 {
			t.Fatalf("实例失败后仍残留 %d 个 handle", n)
		}
		if opened, closed := env.tracker.counts(); opened != 1 || closed != 1 {
			t.Fatalf("实例失败清理计数不对: opened=%d closed=%d", opened, closed)
		}
		if err := os.Remove(filepath.Join(env.root, "x.bin")); err != nil {
			t.Fatalf("实例失败后文件仍未关闭: %v", err)
		}
	})

	t.Run("large-file-chunks-without-whole-file-memory", func(t *testing.T) {
		env := newWasmFSEnv(t, dir)
		const fileSize = int64(8 << 20) // race 下也需在 CallTimeout 内完成；8 个 1MiB 分块仍覆盖分块读取
		path := filepath.Join(env.root, "large.bin")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(fileSize); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("head"), 0); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("tail"), fileSize-4); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		w := env.start("fs-a")
		defer func() { _ = w.Stop(context.Background()) }()

		goruntime.GC()
		var before, after goruntime.MemStats
		goruntime.ReadMemStats(&before)
		h, err := env.open(w, "large.bin")
		if err != nil {
			t.Fatalf("大于旧 16 MiB 上限的大文件应能只读打开: %v", err)
		}
		goruntime.ReadMemStats(&after)
		if delta := after.TotalAlloc - before.TotalAlloc; delta > 8<<20 {
			t.Fatalf("fs.open 分配了 %d 字节，疑似整文件进内存", delta)
		}

		head, eof, err := env.read(w, h, 0, 4)
		if err != nil || string(head) != "head" || eof {
			t.Fatalf("头部读失败: %q eof=%v err=%v", head, eof, err)
		}
		tail, eof, err := env.read(w, h, fileSize-4, 4)
		if err != nil || string(tail) != "tail" || eof {
			t.Fatalf("尾部读失败（恰好读满最后一块应 eof=false）: %q eof=%v err=%v", tail, eof, err)
		}
		if _, eof, err := env.read(w, h, fileSize, 4); err != nil || !eof {
			t.Fatalf("文件末尾应空块+EOF: eof=%v err=%v", eof, err)
		}

		chunk, eof, err := env.read(w, h, 0, capability.MaxReadBytesPerCall)
		if err != nil || len(chunk) != capability.MaxReadBytesPerCall || eof {
			t.Fatalf("1 MiB 分块读取失败: len=%d eof=%v err=%v", len(chunk), eof, err)
		}

		m, err := env.call(w, "ReadAll", map[string]any{"handle": h})
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if size, _ := m["size"].(float64); int64(size) != fileSize {
			t.Fatalf("ReadAll 读到 %v 字节，want %d", m["size"], fileSize)
		}
		if chunks, _ := m["chunks"].(float64); chunks <= 1 {
			t.Fatalf("大文件应分多块读完: chunks=%v", m["chunks"])
		}
	})
}
