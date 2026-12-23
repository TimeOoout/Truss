// 本文件（exec.go）：External 插件的子进程运行时。
//
// 插件 bind 到 :0 再上报端口，避免宿主先占端口的竞态；调用走 localhost HTTP，便于任意语言实现与手工 curl 调试。
//
// truss: v2.0.0-alpha

package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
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

// 读取上限。插件是不可信代码，不能让它用一个超大响应把宿主内存吃光。
const (
	maxHealthBody    = 64 << 10 // 健康检查响应只用来判断状态
	maxCallResponse  = 8 << 20  // 单次调用响应上限
	maxAddrLineBytes = 1 << 20  // 上报地址的单行长度上限
)

// Exec 是 exec 插件的运行时：子进程 + localhost HTTP。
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

	// 插件的工作目录与数据目录（由注册表分配，见 registry.DataDirFor）。
	workDir string
	dataDir string

	// allowExternalCommand 供 python 运行时等宿主自选解释器使用：解释器位于 PATH 不属于插件目录；
	// 清单侧 runtime.command（脚本文件名）仍受 M-005 bare-command 与下面的脚本名校验约束。
	allowExternalCommand bool

	// token 是调用插件时要带的令牌，插件用它确认"调用方是宿主"。
	token string

	// 健康检查方式，来自清单的 runtime.health。
	// 空字符串等价于 http（GET /health），保持对早期清单的兼容。
	healthType string
	healthTool string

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

	// tree 负责整棵进程树的终止（B6）：Windows 用 Job Object（失败退回 taskkill /T），
	// Unix 用独立进程组。Process.Kill 只杀直接子进程，Windows 上孤儿进程会占住产物句柄。
	tree procTree
}

// ExecOption 是可选配置。
type ExecOption func(*Exec)

// WithExternalCommand 允许 Exec 的命令来自插件目录之外（仅供宿主自选的 Python 解释器等；勿用于清单 command）。
func WithExternalCommand() ExecOption {
	return func(e *Exec) { e.allowExternalCommand = true }
}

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

// WithToken 设置调用插件时携带的令牌。
func WithToken(token string) ExecOption {
	return func(e *Exec) { e.token = token }
}

// filteredEnv 继承宿主环境，但剔除框架控制的敏感变量，再追加插件专属值。
func filteredEnv(inherited []string, extra ...string) []string {
	// 键名大小写不敏感：Windows 上 truss_insecure 与 TRUSS_INSECURE 是同一个变量，
	// 精确匹配会漏掉小写形态（CR-076）。
	blocked := map[string]bool{
		"TRUSS_INSECURE":      true,
		"TRUSS_HOST_TOKEN":    true,
		"TRUSS_HOST_ADDR":     true,
		"TRUSS_PLUGIN_CONFIG": true,
	}
	out := make([]string, 0, len(inherited)+len(extra))
	for _, kv := range inherited {
		if i := strings.IndexByte(kv, '='); i > 0 && blocked[strings.ToUpper(kv[:i])] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

// WithWorkDir 设置插件的工作目录与数据目录。
//
// 工作目录就是插件自己的目录（产物所在处）；数据目录是注册表分配的
// .data/<publisher>/<name>，跨版本保留。
func WithWorkDir(dir, dataDir string) ExecOption {
	return func(e *Exec) {
		e.workDir = dir
		e.dataDir = dataDir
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
func NewExecFromManifest(m *manifest.Manifest, opts ...ExecOption) (*Exec, error) {
	if m.Declared.Mode != manifest.ModeExec {
		return nil, fmt.Errorf("runtime: 清单模式是 %q，不是 exec", m.Declared.Mode)
	}
	if strings.TrimSpace(m.Declared.Runtime.Command) == "" {
		return nil, errors.New("runtime: 清单缺少 runtime.command")
	}

	e, err := NewExec(m.Declared.Runtime.Command, m.Declared.Runtime.Args, opts...)
	if err != nil {
		return nil, err
	}

	// 健康检查的超时与清单对齐：插件作者更清楚自己需要多久才就绪。
	if ms := m.Declared.Runtime.Health.TimeoutMs; ms > 0 {
		e.healthTimeout = time.Duration(ms) * time.Millisecond
	}

	// 健康检查方式：清单声明了就用声明的方式，没声明就退回 GET /health。
	e.healthType = m.Declared.Runtime.Health.Type
	e.healthTool = m.Declared.Runtime.Health.Tool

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

	// 相对路径按插件目录解析：exec.Command 只查 PATH，不会看 cmd.Dir。
	// 清单里的 command 是相对产物名（plugin.exe），必须补成绝对路径。
	cmdPath := e.command
	if !filepath.IsAbs(cmdPath) && e.workDir != "" {
		cmdPath = filepath.Join(e.workDir, cmdPath)
	}

	// 纵深防御：即使校验被绕过，也不允许执行插件目录之外的东西（宿主自选解释器除外）。
	if e.workDir != "" && !e.allowExternalCommand {
		base := filepath.Clean(e.workDir) + string(os.PathSeparator)
		if !strings.HasPrefix(filepath.Clean(cmdPath)+string(os.PathSeparator), base) {
			return fmt.Errorf("runtime: 命令逃出插件目录: %q", cmdPath)
		}
	}

	cmd := exec.Command(cmdPath, e.args...)
	// 继承宿主环境，但滤掉框架自己的敏感变量：
	// 插件不该看到宿主的 TRUSS_INSECURE（那会关掉它自己的 /call 鉴权，CR-053），
	// 也不该继承别处的 HOST_TOKEN / HOST_ADDR。
	cmd.Env = filteredEnv(os.Environ(), e.env...)
	cmd.Stderr = e.stderr

	// 工作目录 = 插件自己的目录；数据目录由注册表分配，跨版本保留。
	if e.workDir != "" {
		cmd.Dir = e.workDir
	}
	if e.workDir != "" {
		cmd.Env = append(cmd.Env, "TRUSS_PLUGIN_DIR="+e.workDir)
	}
	if e.dataDir != "" {
		cmd.Env = append(cmd.Env, "TRUSS_PLUGIN_DATA="+e.dataDir)
	}

	// 用注入 writer 而不是 StdoutPipe：os/exec 文档要求「读完 pipe 之前不要
	// 调 Wait」，而我们必须在 Start 返回前就让 Wait 跑起来（好尽早关闭 exited）。
	// 注入 io.Writer 后，exec 会在 Wait 内部同步排空输出，时序问题消失。
	addrCh := make(chan string, 1)
	cmd.Stdout = &addrScanner{addr: addrCh}

	// 进程树准备（B6）：Unix 设为新进程组；Windows 在 Start 成功后挂 Job。
	e.tree.prepare(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("runtime: 启动 %q 失败: %w", e.command, err)
	}

	// 立刻把 cmd 记下来：后面任何一条失败路径都必须能杀掉它，
	// 否则会留下孤儿进程（早期版本在启动超时路径上漏杀，导致测试二进制删不掉）。
	e.cmd = cmd
	e.tree.attach(cmd)

	// 子进程退出时关闭 exited，让等待中的调用立刻失败而不是等到超时。
	go func() {
		_ = cmd.Wait()
		close(e.exited)
	}()

	select {
	case addr := <-addrCh:
		normalized, err := normalizeAddr(addr)
		if err != nil {
			_ = e.killLocked()
			e.failed = true
			return err
		}
		e.addr = normalized
	case <-e.exited:
		// 进程没上报地址就退出了。killLocked 是幂等的，这里只是保证清理。
		_ = e.killLocked()
		e.failed = true
		return fmt.Errorf("runtime: 插件在启动阶段退出: %s", e.stderr.String())
	case <-startCtx.Done():
		_ = e.killLocked()
		e.failed = true
		return fmt.Errorf("%w: 等待插件上报地址（%s）", ErrTimeout, e.startupTimeout)
	}

	e.started = true
	return nil
}

// addrScanner 从子进程 stdout 里提取 TRUSS_ADDR 行。
//
// 它同时负责排空 stdout：即使插件疯狂打日志，也只会被逐行丢弃，
// 不会因为管道写满把子进程卡住。
type addrScanner struct {
	mu   sync.Mutex
	buf  []byte
	addr chan<- string
}

func (s *addrScanner) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.buf = append(s.buf, p...)
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			break
		}
		line := string(s.buf[:i])
		s.buf = s.buf[i+1:]
		if rest, ok := strings.CutPrefix(line, addrPrefix); ok {
			select {
			case s.addr <- strings.TrimSpace(rest):
			default: // 只取第一行，后面的忽略
			}
		}
	}

	// 插件如果打印一条永不换行的超长行，不能让它无限吃内存。
	if len(s.buf) > maxAddrLineBytes {
		s.buf = s.buf[len(s.buf)-maxAddrLineBytes:]
	}
	return len(p), nil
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

	// 清单声明 none：作者明确表示不需要探活，直接通过。
	if e.healthType == "none" {
		return nil
	}

	deadline := time.Now().Add(e.healthTimeout)
	var last error
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if last == nil {
				last = ErrUnhealthy
			}
			return fmt.Errorf("%w: %v", ErrUnhealthy, last)
		}

		// 每次尝试都用「剩余时间」派生 context。
		// 只用外层 ctx 的话，插件如果 accept 之后永不响应，Do 会一直阻塞——
		// healthTimeout 就变成了"重试间隔"而不是"总超时"。
		attemptCtx, cancel := context.WithTimeout(ctx, remaining)
		last = e.probe(attemptCtx, addr, remaining)
		cancel()
		if last == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// probe 执行一次健康检查，返回 nil 表示健康。
//
// 三种方式对应清单里 health.type 的取值：
//
//	http（默认）  GET /health
//	call          调用 health.tool 指定的工具
//	tcp           连一下监听端口
func (e *Exec) probe(ctx context.Context, addr string, remaining time.Duration) error {
	switch e.healthType {
	case "call":
		if e.healthTool == "" {
			return fmt.Errorf("%w: type=call 但未指定 tool", ErrUnhealthy)
		}
		if _, err := e.Call(ctx, e.healthTool, nil); err != nil {
			return err
		}
		return nil

	case "tcp":
		conn, err := net.DialTimeout("tcp", addr, remaining)
		if err != nil {
			return err
		}
		_ = conn.Close()
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+PathHealth, nil)
	if err != nil {
		return err
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 健康检查的响应内容没有意义，但仍要限长读取，避免超大响应吃内存。
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxHealthBody))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: 状态码 %d", ErrUnhealthy, resp.StatusCode)
	}
	return nil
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
	if e.token != "" {
		req.Header.Set("X-Truss-Token", e.token)
	}
	if d := CallDepth(ctx); d > 0 {
		req.Header.Set(CallDepthHeader, fmt.Sprintf("%d", d))
	}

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

	// 限长读取：插件是不可信代码，不能用超大响应把宿主内存吃光。
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCallResponse+1))
	if err != nil {
		return nil, fmt.Errorf("runtime: 读取插件响应失败: %w", err)
	}
	if len(raw) > maxCallResponse {
		return nil, fmt.Errorf("runtime: 插件响应超过 %d 字节上限", maxCallResponse)
	}

	var out CallResponse
	if err := json.Unmarshal(raw, &out); err != nil {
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
// 先终止整棵进程树（B6），再兜底结束根进程。
func (e *Exec) killLocked() error {
	if e.cmd == nil || e.cmd.Process == nil {
		e.tree.close()
		return nil
	}

	pid := e.cmd.Process.Pid
	if !e.tree.kill(pid) {
		// 树机制没有完成终止（Job 挂载/终止失败、taskkill 不可用）时的兜底。
		if err := e.cmd.Process.Kill(); err != nil {
			// 进程可能已经退出（例如 taskkill 已杀掉），这不是错误。
			if !errors.Is(err, os.ErrProcessDone) {
				e.tree.close()
				e.started = false
				return fmt.Errorf("runtime: 终止子进程失败: %w", err)
			}
		}
	}

	select {
	case <-e.exited:
	case <-time.After(3 * time.Second):
		// 兜底：进程不响应时不再无限等，让调用方继续。
	}

	e.tree.close()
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

// normalizeAddr 补全 scheme 并校验地址确实指向本机。
//
// 不信任插件上报的任意主机：exec 插件本来就有网络权限，但宿主不该
// 主动把调用数据 POST 到一个外部地址——那等于给插件一个免费的数据外发通道。
func normalizeAddr(addr string) (string, error) {
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "http://"), "https://")
	if strings.ContainsAny(addr, "/?#@\\") || strings.TrimSpace(addr) != addr {
		return "", fmt.Errorf("runtime: 插件上报的地址 %q 含不允许的字符", addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("runtime: 插件上报的地址 %q 不合法: %w", addr, err)
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return "", fmt.Errorf("runtime: 插件上报的地址 %q 端口非法", addr)
	}
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", fmt.Errorf("runtime: 插件上报的地址 %q 不是本机回环地址", addr)
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(p)), nil
}

// lineBuffer 保留最近 N 行输出，用于失败时给出可读的诊断信息。
//
// 不用无限缓冲：插件可能疯狂打日志，把内存吃光。
// 按「整行」入库，半行留在 partial 里等待下一次写入——否则一次 Write
// 恰好截断在中间时，日志会被拆成两行，诊断信息读起来是断的。
type lineBuffer struct {
	mu      sync.Mutex
	max     int
	lines   []string
	partial []byte
}

func newLineBuffer(max int) *lineBuffer {
	return &lineBuffer{max: max}
}

func (b *lineBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.partial = append(b.partial, p...)
	for {
		i := bytes.IndexByte(b.partial, '\n')
		if i < 0 {
			break
		}
		b.push(string(b.partial[:i]))
		b.partial = b.partial[i+1:]
	}

	// 插件打印一条永不换行的超长行时，保住尾部即可。
	if len(b.partial) > 64<<10 {
		b.partial = b.partial[len(b.partial)-(64<<10):]
	}
	return len(p), nil
}

// push 追加一行并裁剪到上限。调用方需持有锁。
func (b *lineBuffer) push(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	b.lines = append(b.lines, line)
	if len(b.lines) > b.max {
		b.lines = b.lines[len(b.lines)-b.max:]
	}
}

func (b *lineBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	out := append([]string(nil), b.lines...)
	if len(b.partial) > 0 {
		out = append(out, string(b.partial))
	}
	return strings.Join(out, "\n")
}
