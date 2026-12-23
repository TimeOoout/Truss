// 本文件（wasm.go）：wasip1 WASM 插件运行时（M10 第一版，wazero）。
//
// 协议：宿主启动 wazero 实例（WASI + stdin/stdout 管道），sdk wasip1 的 Serve 从 stdin 读 NDJSON 请求、
// 向 stdout 写应答；Start 等首行 {"truss":"ready"}，Call 发一行请求并等一行应答。
// 工具调用 + sdk.Config；ReadFile/WriteFile/Stat/List/Call/事件总线/DataDir 经 stdio 能力桥（host_id）/
// WASI 环境可用；不 preopen 插件目录、不接网络。Startup 也可发 host_id 能力请求（Start 的 ready 循环处理）。
// 句柄式只读 fs.open/read/close 也经同一 host_id 能力桥，句柄表与关闭清理在 wasm_fs.go。
//
// truss: v2.3.0-alpha
package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// WasmConfig 是 wasm 运行时的配置。
type WasmConfig struct {
	WorkDir        string
	Env            []string
	StartupTimeout time.Duration
	HealthTimeout  time.Duration
	CallTimeout    time.Duration

	// Capability 是 wasm SDK 的宿主能力桥：插件在工具里发 {"host_id","capability","args"}，
	// 宿主在这里经 app 的能力网关执行后把 {"host_id","data"|"error"} 写回 stdin。
	// 为 nil 时 wasm 能力请求返回错误（wasm 第一版无能力）。
	Capability func(ctx context.Context, capability string, args map[string]string) (any, error)

	// OpenFile 是 wasm 句柄式 fs.open 的宿主入口（校验/审计由 app 经 capability.Host 完成）。
	// 为 nil 时 fs.open 返回明确错误。返回的文件由本 Wasm 实例的句柄表持有并负责关闭。
	OpenFile func(ctx context.Context, path, mode string) (WasmFile, error)

	// Audit 记录句柄式 fs.read / fs.close 的 capability.call / capability.denied；
	// fs.open 的审计在 OpenFile 回调内记录。为 nil 时不记。
	Audit func(event string, fields map[string]any)
}

// Wasm 是一个 wasip1 插件实例（一次性，Start→Call→Stop）。
type Wasm struct {
	mu sync.Mutex

	manifest *manifest.Manifest
	cfg      WasmConfig
	wasmPath string

	started bool
	stopped bool
	failed  bool

	stdinW  *io.PipeWriter
	stdoutR *io.PipeReader
	reader  *bufio.Reader
	mod     interface {
		Close(context.Context) error
	}
	rt         interface{ Close(context.Context) error }
	callSem    chan struct{}
	nextID     uint64
	done       chan struct{}
	exitErr    error
	stderr     *lockedBuffer
	startupErr error
	runCancel  context.CancelFunc

	pluginName     string
	handles        map[uint64]*fileHandle
	nextHandle     uint64
	handlesClosing bool
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.b.Len() >= 64<<10 {
		return len(p), nil // 最多保留 64 KiB 诊断尾部，避免恶意 stderr 撑爆宿主内存
	}
	if b.b.Len()+len(p) > 64<<10 {
		p = p[:64<<10-b.b.Len()]
	}
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// NewWasmFromManifest 构造 wasm 运行时；module 路径 = WorkDir + declared.runtime.entry。
func NewWasmFromManifest(m *manifest.Manifest, cfg WasmConfig) (*Wasm, error) {
	if m.Declared.Mode != manifest.ModeWasm {
		return nil, fmt.Errorf("runtime: 清单模式是 %q，不是 wasm", m.Declared.Mode)
	}
	entry := strings.TrimSpace(m.Declared.Runtime.Entry)
	if entry == "" {
		return nil, errors.New("runtime: wasm 插件缺少 runtime.entry")
	}
	if cfg.WorkDir == "" {
		return nil, errors.New("runtime: wasm 缺少插件工作目录")
	}
	if cfg.StartupTimeout <= 0 {
		cfg.StartupTimeout = DefaultStartupTimeout
	}
	if cfg.HealthTimeout <= 0 {
		cfg.HealthTimeout = DefaultHealthTimeout
	}
	if cfg.CallTimeout <= 0 {
		cfg.CallTimeout = DefaultCallTimeout
	}
	w := &Wasm{
		manifest: m, cfg: cfg, pluginName: m.Declared.Name,
		stderr: &lockedBuffer{}, callSem: make(chan struct{}, 1),
		handles: make(map[uint64]*fileHandle),
	}
	path := filepath.Join(cfg.WorkDir, entry)
	absDir, err1 := filepath.Abs(cfg.WorkDir)
	absPath, err2 := filepath.Abs(path)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("runtime: wasm 路径无效: %v %v", err1, err2)
	}
	if rel, err := filepath.Rel(absDir, absPath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, fmt.Errorf("runtime: wasm 入口逃出插件目录: %q", entry)
	}
	w.wasmPath = absPath
	return w, nil
}

// Start 实例化 wasm 模块并等待 SDK 的 ready 行。
func (w *Wasm) Start(ctx context.Context) error {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return ErrAlreadyStarted
	}
	if w.stopped {
		w.mu.Unlock()
		return ErrStopped
	}
	if w.failed {
		w.mu.Unlock()
		return ErrNotRestartable
	}
	w.started = true
	cfg := w.cfg
	path := w.wasmPath
	wasmBytes, err := os.ReadFile(path)
	w.mu.Unlock()
	if err != nil {
		w.setFailed()
		return fmt.Errorf("runtime: 读取 wasm 失败: %w", err)
	}

	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(1024)) // 64 MiB 上限，避免 wasm 撑爆宿主内存
	w.mu.Lock()
	w.rt = rt
	w.mu.Unlock()
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		w.setFailed()
		_ = rt.Close(ctx)
		return fmt.Errorf("runtime: 初始化 WASI 失败: %w", err)
	}

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	w.mu.Lock()
	w.stdinW, w.stdoutR = stdinW, stdoutR
	w.reader = bufio.NewReader(stdoutR)
	w.done = make(chan struct{})
	w.mu.Unlock()

	modCfg := wazero.NewModuleConfig().
		WithStdin(stdinR).WithStdout(stdoutW).WithStderr(w.stderr).
		WithStartFunctions(). // 不自动调 _start：它要常驻读 stdin，必须在 goroutine 里启动
		WithArgs(w.manifest.Declared.Runtime.Args...).
		WithName("")
	for _, kv := range cfg.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			modCfg = modCfg.WithEnv(k, v)
		}
	}
	mod, err := rt.InstantiateWithConfig(ctx, wasmBytes, modCfg)
	if err != nil {
		w.setFailed()
		_ = stdinW.Close()
		_ = stdoutR.Close()
		_ = rt.Close(ctx)
		return fmt.Errorf("runtime: 实例化 wasm 失败: %w", err)
	}
	w.mu.Lock()
	w.mod = mod
	w.mu.Unlock()

	start := mod.ExportedFunction("_start")
	if start == nil {
		w.setFailed()
		_ = mod.Close(ctx)
		_ = rt.Close(ctx)
		return errors.New("runtime: wasm 模块没有导出 _start（需要 GOOS=wasip1 的 Go 可执行模块）")
	}
	runCtx, runCancel := context.WithCancel(context.Background())
	w.mu.Lock()
	w.runCancel = runCancel
	w.mu.Unlock()
	go func() {
		_, runErr := start.Call(runCtx)
		// 实例自然退出或崩溃：在 close(done) 前关闭并清空本实例全部句柄。
		w.closeAllHandles()
		w.mu.Lock()
		w.exitErr = runErr
		w.mu.Unlock()
		close(w.done)
	}()

	// 等 ready 行（超时 / 提前退出 / 非法 ready 都失败）。
	timer := time.NewTimer(cfg.StartupTimeout)
	defer timer.Stop()
	startCtx, cancelStart := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancelStart()
	for {
		lineCh := make(chan readLineResult, 1)
		go func() {
			line, rerr := readWasmLine(w.reader)
			lineCh <- readLineResult{line: line, err: rerr}
		}()
		select {
		case <-ctx.Done():
			w.setFailed()
			_ = w.shutdown(context.Background())
			return fmt.Errorf("runtime: 等待 wasm ready 取消: %w", ctx.Err())
		case <-timer.C:
			w.setFailed()
			_ = w.shutdown(context.Background())
			return fmt.Errorf("%w: wasm 启动超时（%s）", ErrTimeout, cfg.StartupTimeout)
		case <-w.done:
			w.setFailed()
			_ = w.shutdown(context.Background())
			w.mu.Lock()
			runErr := w.exitErr
			w.mu.Unlock()
			return fmt.Errorf("runtime: wasm 在 ready 前退出: %v\n%s", runErr, w.stderr.String())
		case res := <-lineCh:
			if res.err != nil {
				w.setFailed()
				_ = w.shutdown(context.Background())
				return fmt.Errorf("runtime: wasm ready 读取失败: %v\n%s", res.err, w.stderr.String())
			}
			var ready struct {
				Truss      string            `json:"truss"`
				Tools      []string          `json:"tools"`
				HostID     uint64            `json:"host_id"`
				Capability string            `json:"capability"`
				Args       map[string]string `json:"args"`
			}
			if err := json.Unmarshal(res.line, &ready); err != nil {
				w.setFailed()
				_ = w.shutdown(context.Background())
				return fmt.Errorf("runtime: wasm ready 行非法: %q\n%s", strings.TrimSpace(string(res.line)), w.stderr.String())
			}
			if ready.HostID != 0 {
				// Startup 钩子里可以调用能力（之前没有 ready 行不代表不能工作）。
				if err := w.replyCapability(startCtx, ready.HostID, ready.Capability, ready.Args, stdinW); err != nil {
					w.setFailed()
					failCtx, cancelFail := context.WithTimeout(context.Background(), 500*time.Millisecond)
					_ = w.shutdown(failCtx)
					cancelFail()
					return err
				}
				continue
			}
			if ready.Truss != "ready" {
				w.setFailed()
				_ = w.shutdown(context.Background())
				return fmt.Errorf("runtime: wasm ready 行非法: %q\n%s", strings.TrimSpace(string(res.line)), w.stderr.String())
			}
			return nil
		}
	}
}

type readLineResult struct {
	line []byte
	err  error
}

const maxWasmLineBytes = 8 << 20

// readWasmLine 读取一行 NDJSON，但限制单行上限，避免插件打印无换行的超长行撑爆宿主内存。
func readWasmLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf)+len(frag) > maxWasmLineBytes {
			return nil, fmt.Errorf("runtime: wasm 输出行超过 %d 字节", maxWasmLineBytes)
		}
		buf = append(buf, frag...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return buf, err
		}
		return buf, nil
	}
}

type wasmCallKey struct{}

// writePipe 是带 context 上界的 io.Pipe 写入：io.PipeWriter.Write 在无读方时会永久阻塞。
func writePipe(ctx context.Context, w *io.PipeWriter, data []byte) error {
	ch := make(chan error, 1)
	go func() {
		_, err := w.Write(data)
		ch <- err
	}()
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Wasm) replyCapability(ctx context.Context, hostID uint64, capName string, args map[string]string, stdinW *io.PipeWriter) error {
	reply := map[string]any{"host_id": hostID}
	if result, err := w.execCapability(ctx, capName, args); err != nil {
		reply["error"] = err.Error()
	} else {
		reply["data"] = result
	}
	encoded, _ := json.Marshal(reply)
	encoded = append(encoded, '\n')
	if err := writePipe(ctx, stdinW, encoded); err != nil {
		return fmt.Errorf("runtime: 写 wasm 能力应答失败: %w", err)
	}
	return nil
}

func (w *Wasm) setFailed() {
	w.mu.Lock()
	w.failed = true
	w.mu.Unlock()
}

// failStop 把实例标为失败并同步关闭（含句柄清理），供 Call 的协议/管道错误路径复用。
func (w *Wasm) failStop() {
	w.setFailed()
	failCtx, cancelFail := context.WithTimeout(context.Background(), 500*time.Millisecond)
	_ = w.shutdown(failCtx)
	cancelFail()
}

// Health 检查模块仍在运行（第一版不额外 ping）。
func (w *Wasm) Health(ctx context.Context) error {
	w.mu.Lock()
	started, stopped, failed := w.started, w.stopped, w.failed
	done := w.done
	w.mu.Unlock()
	if stopped {
		return ErrStopped
	}
	if failed {
		return ErrUnhealthy
	}
	if !started {
		return ErrNotStarted
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		w.mu.Lock()
		err := w.exitErr
		w.mu.Unlock()
		return fmt.Errorf("%w: wasm 已退出: %v", ErrUnhealthy, err)
	default:
		return nil
	}
}

// Call 发一行 NDJSON 请求并读回对应 id 的应答。
func (w *Wasm) Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	if ctx.Value(wasmCallKey{}) == w {
		// 同一调用栈里的重入（如 wasm 工具内 Publish 给自订阅 topic → bus 同步投递回本实例）不能等信号量。
		return nil, fmt.Errorf("runtime: wasm 重入调用被拒")
	}
	select {
	case w.callSem <- struct{}{}:
		defer func() { <-w.callSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx = context.WithValue(ctx, wasmCallKey{}, w) // 能力回调的 ctx 带此标记 → 可识别重入
	w.mu.Lock()
	started, stopped, failed := w.started, w.stopped, w.failed
	done := w.done
	stdinW := w.stdinW
	reader := w.reader
	timeout := w.cfg.CallTimeout
	w.mu.Unlock()
	if stopped {
		return nil, ErrStopped
	}
	if !started {
		return nil, ErrNotStarted
	}
	if failed {
		return nil, ErrNotRestartable
	}
	select {
	case <-done:
		return nil, fmt.Errorf("%w: wasm 已退出", ErrUnhealthy)
	default:
	}
	callCtx, cancelCall := context.WithTimeout(ctx, timeout)
	defer cancelCall()
	data := in
	if len(data) == 0 {
		data = json.RawMessage("null")
	}
	w.mu.Lock()
	w.nextID++
	id := w.nextID
	w.mu.Unlock()
	req, err := json.Marshal(struct {
		ID     uint64          `json:"id"`
		Method string          `json:"method"`
		Data   json.RawMessage `json:"data"`
		Depth  int             `json:"depth,omitempty"`
	}{id, method, data, CallDepth(ctx)})
	if err != nil {
		return nil, err
	}
	req = append(req, '\n')
	if err := writePipe(callCtx, stdinW, req); err != nil {
		w.setFailed()
		failCtx, cancelFail := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_ = w.shutdown(failCtx)
		cancelFail()
		if ctx.Err() == nil && callCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("%w: wasm 写请求超时（%s）", ErrTimeout, timeout)
		}
		return nil, fmt.Errorf("runtime: 写 wasm 请求失败: %w", err)
	}
	for {
		lineCh := make(chan readLineResult, 1)
		go func() {
			line, rerr := readWasmLine(reader)
			lineCh <- readLineResult{line: line, err: rerr}
		}()
		select {
		case <-callCtx.Done():
			w.setFailed()
			failCtx, cancelFail := context.WithTimeout(context.Background(), 500*time.Millisecond)
			_ = w.shutdown(failCtx)
			cancelFail()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// 超时不能只 return：终止模块/关闭管道，让旧读回合并使后续调用显式失败。
			return nil, fmt.Errorf("%w: wasm 调用 %s 超时（%s）", ErrTimeout, method, timeout)
		case <-done:
			w.mu.Lock()
			e := w.exitErr
			w.mu.Unlock()
			return nil, fmt.Errorf("%w: wasm 已退出: %v\n%s", ErrUnhealthy, e, w.stderr.String())
		case res := <-lineCh:
			if res.err != nil {
				w.failStop()
				return nil, fmt.Errorf("runtime: 读 wasm 应答失败: %v\n%s", res.err, w.stderr.String())
			}
			var env struct {
				ID         uint64            `json:"id"`
				HostID     uint64            `json:"host_id"`
				Capability string            `json:"capability"`
				Args       map[string]string `json:"args"`
				Data       json.RawMessage   `json:"data"`
				Error      string            `json:"error"`
			}
			if err := json.Unmarshal(res.line, &env); err != nil {
				w.failStop()
				return nil, fmt.Errorf("runtime: wasm 应答不是合法 JSON: %v", err)
			}
			if env.HostID != 0 {
				if err := w.replyCapability(callCtx, env.HostID, env.Capability, env.Args, stdinW); err != nil {
					w.setFailed()
					failCtx, cancelFail := context.WithTimeout(context.Background(), 500*time.Millisecond)
					_ = w.shutdown(failCtx)
					cancelFail()
					return nil, err
				}
				continue // 继续等工具应答；期间可以有多轮宿主能力调用
			}
			if env.ID != id {
				w.failStop()
				return nil, fmt.Errorf("runtime: wasm 应答 id 不匹配: got %d want %d", env.ID, id)
			}
			if env.Error != "" {
				return nil, fmt.Errorf("runtime: 插件执行 %s 失败: %s", method, env.Error)
			}
			if len(env.Data) == 0 {
				env.Data = json.RawMessage("null")
			}
			return env.Data, nil
		}
	}
}

// Stop 关闭 stdin 让 SDK 循环退出，再关模块与 wazero 运行时（幂等）。
func (w *Wasm) Stop(ctx context.Context) error {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return nil
	}
	w.stopped = true
	w.mu.Unlock()
	if err := w.shutdown(ctx); err != nil {
		return err
	}
	return nil
}

func (w *Wasm) shutdown(ctx context.Context) error {
	// 超时 / Stop / 启动失败 / 协议失败：先关闭并清空句柄，再拆管道与 wazero 实例。
	w.closeAllHandles()
	w.mu.Lock()
	stdinW, stdoutR, mod, rt, done, runCancel := w.stdinW, w.stdoutR, w.mod, w.rt, w.done, w.runCancel
	w.mu.Unlock()
	if runCancel != nil {
		runCancel() // WithCloseOnContextDone 会中断 _start（含死循环）
	}
	if stdinW != nil {
		_ = stdinW.Close()
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
	if stdoutR != nil {
		_ = stdoutR.Close()
	}
	var firstErr error
	if mod != nil {
		if err := mod.Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if rt != nil {
		if err := rt.Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
