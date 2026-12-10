package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/manifest"
)

// 协议约定：插件启动后必须向 stdout 打印一行 TRUSS_ADDR=<host:port>。
//
// 为什么由插件报告端口而不是宿主指定：宿主先占一个端口再交给子进程，
// 中间有竞态窗口（端口可能被别的进程抢走）。让插件 bind 到 :0 再回报，
// 是唯一没有竞态的分配方式。
const addrPrefix = "TRUSS_ADDR="

// 默认超时。启动给了 10 秒：进程拉起 + 运行时初始化（WASM 或 HTTP 服务）
// 在慢机器上可能要几秒。
const (
	DefaultStartupTimeout = 10 * time.Second
	DefaultHealthTimeout  = 5 * time.Second
	DefaultCallTimeout    = 30 * time.Second
)

// Exec 是 External 插件的运行时：子进程 + localhost HTTP。
//
// 选择 HTTP 而不是 stdio 管道作为调用通道，原因有三：
//   - 插件可以用任意语言实现，只要会起 HTTP 服务；
//   - 调用天然支持并发（stdio 需要自己做多路复用协议）；
//   - 调试时可以直接 curl 插件，不需要经过宿主。
type Exec struct {
	command string
	args    []string
	env     []string

	startupTimeout time.Duration
	healthTimeout  time.Duration
	callTimeout    time.Duration

	mu      sync.Mutex
	cmd     *exec.Cmd
	addr    string
	client  *http.Client
	stderr  *lineBuffer
	started bool
	stopped bool
	failed  bool // 启动失败过；实例不可再用

	// exited 在子进程退出时关闭，用于让等待中的调用尽快失败。
	exited chan struct{}
}

// ExecOption 是可选配置。
type ExecOption func(*Exec)

// WithEnv 追加子进程的环境变量（形如 KEY=VALUE）。
func WithEnv(env ...string) ExecOption {
	return func(e *Exec) { e.env = append(e.env, env...) }
}

// WithTimeouts 覆盖默认超时，零值表示保持默认。
func WithTimeouts(startup, health, call time.Duration) ExecOption {
	return func(e *Exec) {
		if startup > 0 {
			e.startupTimeout = startup
		}
		if health > 0 {
			e.healthTimeout = health
		}
		if call > 0 {
			e.callTimeout = call
		}
	}
}

// NewExec 用命令与参数构造子进程运行时。
func NewExec(command string, args []string, opts ...ExecOption) (*Exec, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New("runtime: command 不能为空")
	}
	e := &Exec{
		command:        command,
		args:           args,
		startupTimeout: DefaultStartupTimeout,
		healthTimeout:  DefaultHealthTimeout,
		callTimeout:    DefaultCallTimeout,
		client:         &http.Client{},
		stderr:         newLineBuffer(40),
		exited:         make(chan struct{}),
	}
	for _, opt := range opts {
		opt(e)
	}
	return e, nil
}

// NewExecFromManifest 按清单里的运行时配置构造。
//
// 只接受 external 模式：native（WASM）由另一套实现负责。
func NewExecFromManifest(m *manifest.Manifest) (*Exec, error) {
	if m.Declared.Mode != manifest.ModeExternal {
		return nil, fmt.Errorf("runtime: 清单模式是 %q，不是 external", m.Declared.Mode)
	}
	if strings.TrimSpace(m.Declared.Runtime.Command) == "" {
		return nil, errors.New("runtime: 清单缺少 runtime.command")
	}

	e, err := NewExec(m.Declared.Runtime.Command, m.Declared.Runtime.Args)
	if err != nil {
		return nil, err
	}

	// 健康检查的超时与清单对齐：插件作者更清楚自己需要多久才就绪。
	if ms := m.Declared.Runtime.Health.TimeoutMs; ms > 0 {
		e.healthTimeout = time.Duration(ms) * time.Millisecond
	}

	// 把插件身份注入环境变量，便于插件打日志、也便于排查多实例问题。
	e.env = append(e.env,
		"TRUSS_PLUGIN_NAME="+m.Declared.Name,
		"TRUSS_PLUGIN_VERSION="+m.Declared.Version,
	)
	return e, nil
}

// Start 启动子进程并等待它上报监听地址。
//
// 一次性语义：Start 失败后这个实例就作废了（返回 ErrNotRestartable），
// 需要重试时请重新 NewExec。这样 exited 通道、cmd、addr 都不必支持复用，
// 避免「第二次 Start 关闭已关闭的 channel」导致 panic。
func (e *Exec) Start(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.started {
		return ErrAlreadyStarted
	}
	if e.stopped {
		return ErrStopped
	}
	if e.failed {
		return ErrNotRestartable
	}

	startCtx, cancel := context.WithTimeout(ctx, e.startupTimeout)
	defer cancel()

	cmd := exec.Command(e.command, e.args...)
	cmd.Env = append(os.Environ(), e.env...)
	cmd.Stderr = e.stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("runtime: 接管 stdout 失败: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("runtime: 启动 %q 失败: %w", e.command, err)
	}

	// 立刻把 cmd 记下来：后面任何一条失败路径都必须能杀掉它，
	// 否则会留下孤儿进程（早期版本在启动超时路径上漏杀，导致测试二进制删不掉）。
	e.cmd = cmd

	// 子进程退出时关闭 exited，让等待中的调用立刻失败而不是等到超时。
	go func() {
		_ = cmd.Wait()
		close(e.exited)
	}()

	addrCh := make(chan string, 1)
	go func() {
		defer close(addrCh)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if rest, ok := strings.CutPrefix(line, addrPrefix); ok {
				select {
				case addrCh <- strings.TrimSpace(rest):
				default:
				}
			}
			// 其余输出继续排空，避免管道写满把子进程卡住。
		}
	}()

	select {
	case addr, ok := <-addrCh:
		if !ok || addr == "" {
			_ = e.killLocked()
			e.failed = true
			return fmt.Errorf("runtime: 插件在启动阶段退出: %s", e.stderr.String())
		}
		e.addr = normalizeAddr(addr)
	case <-startCtx.Done():
		_ = e.killLocked()
		e.failed = true
		return fmt.Errorf("%w: 等待插件上报地址（%s）", ErrTimeout, e.startupTimeout)
	}

	e.started = true
	return nil
}

// Health 探测插件是否就绪，按 healthTimeout 重试。
//
// 重试而不是只探一次：插件打印地址时 HTTP 服务可能还没开始 accept，
// 差几毫秒就会误判失败。
func (e *Exec) Health(ctx context.Context) error {
	e.mu.Lock()
	addr, started := e.addr, e.started
	e.mu.Unlock()

	if !started {
		return ErrNotStarted
	}

	deadline := time.Now().Add(e.healthTimeout)
	var last error
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+PathHealth, nil)
		if err != nil {
			return err
		}
		resp, err := e.client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			last = fmt.Errorf("%w: 状态码 %d", ErrUnhealthy, resp.StatusCode)
		} else {
			last = err
		}

		if time.Now().After(deadline) {
			if last == nil {
				last = ErrUnhealthy
			}
			return fmt.Errorf("%w: %v", ErrUnhealthy, last)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Call 调用插件的一个方法。
func (e *Exec) Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	e.mu.Lock()
	addr, started, stopped := e.addr, e.started, e.stopped
	e.mu.Unlock()

	if stopped {
		return nil, ErrStopped
	}
	if !started {
		return nil, ErrNotStarted
	}

	callCtx, cancel := context.WithTimeout(ctx, e.callTimeout)
	defer cancel()

	body, err := json.Marshal(CallRequest{Method: method, Data: in})
	if err != nil {
		return nil, fmt.Errorf("runtime: 编码调用载荷失败: %w", err)
	}

	req, err := http.NewRequestWithContext(callCtx, http.MethodPost,
		"http://"+addr+PathCall, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		select {
		case <-e.exited:
			return nil, fmt.Errorf("%w: 插件进程已退出", ErrStopped)
		default:
		}
		return nil, fmt.Errorf("runtime: 调用 %s 失败: %w", method, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("runtime: 插件返回状态码 %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var out CallResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("runtime: 解析插件响应失败: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("runtime: 插件执行 %s 失败: %s", method, out.Error)
	}
	return out.Data, nil
}

// Stop 终止子进程。可重复调用。
func (e *Exec) Stop(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.stopped {
		return nil
	}
	e.stopped = true

	if e.cmd == nil {
		return nil
	}
	return e.killLocked()
}

// killLocked 结束子进程并等待它真正退出。调用方必须持有锁。
//
// 等待是必要的：Process.Kill 只是发信号，进程可能还在退出中。
// 不等的话，调用方紧接着删文件/复用端口会偶发失败（Windows 上尤甚）。
func (e *Exec) killLocked() error {
	if e.cmd == nil || e.cmd.Process == nil {
		return nil
	}

	if err := e.cmd.Process.Kill(); err != nil {
		// 进程可能已经退出，这不是错误。
		if !errors.Is(err, os.ErrProcessDone) {
			e.started = false
			return fmt.Errorf("runtime: 终止子进程失败: %w", err)
		}
	}

	select {
	case <-e.exited:
	case <-time.After(3 * time.Second):
		// 兜底：进程不响应时不再无限等，让调用方继续。
	}

	e.started = false
	return nil
}

// Addr 返回插件监听地址（调试用，未启动时为空）。
func (e *Exec) Addr() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.addr
}

// Stderr 返回子进程最近的标准错误输出（调试用）。
func (e *Exec) Stderr() string { return e.stderr.String() }

// normalizeAddr 补全 scheme，容忍插件只打印 host:port 的情况。
func normalizeAddr(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return strings.TrimPrefix(strings.TrimPrefix(addr, "http://"), "https://")
	}
	return addr
}

// lineBuffer 保留最近 N 行输出，用于失败时给出可读的诊断信息。
//
// 不用无限缓冲：插件可能疯狂打日志，把内存吃光。
type lineBuffer struct {
	mu    sync.Mutex
	max   int
	lines []string
}

func newLineBuffer(max int) *lineBuffer {
	return &lineBuffer{max: max}
}

func (b *lineBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		b.lines = append(b.lines, line)
		if len(b.lines) > b.max {
			b.lines = b.lines[len(b.lines)-b.max:]
		}
	}
	return len(p), nil
}

func (b *lineBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}
