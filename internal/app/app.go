// Package app 是组装点（composition root），负责把各子系统拼起来并管理进程生命周期。
//
// 依赖方向是单向的：
//
//	cmd/truss → app → {httpapi, gate, repair, scheduler, runtime}
//
// 图中没有 registry 与 bus：它们还没实现（见 ROADMAP M4 / M8），
// 实现之后接入这里，仍然保持"只有 app 认识所有子系统"。
//
// 任何子系统都不应该反过来 import app。这条规则保证了 app 可以随时重写
// 组装逻辑，而不会牵连底层实现。
//
// 本文件（app.go）：组装点：注册表、日志、调度器、能力网关与 HTTP 生命周期。
//
// truss: v1.0.9-beta.2
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/logging"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/internal/scheduler"
)

// Config 是进程级配置。
//
// 现在只有两个字段，后续会扩展为从配置文件/环境变量解析。
// 把它做成结构体而不是一堆函数参数，是为了加字段时不破坏调用方。
type Config struct {
	// Addr 是 HTTP 监听地址，例如 "127.0.0.1:8420"。
	Addr string

	// Version 是构建时注入的版本号，仅用于日志和 /healthz 返回。
	Version string

	// DataDir 是数据根目录（注册表索引 + 插件产物）。
	// 为空时用系统配置目录下的 truss（Linux: ~/.config/truss，Windows: %AppData%\truss）。
	DataDir string
}

// Run 启动框架，阻塞直到 ctx 被取消或发生不可恢复的错误。
//
// 返回 nil 表示正常退出（收到了取消信号）；返回 error 表示启动失败
// 或运行期出现致命错误。
func Run(ctx context.Context, cfg Config) error {
	// 先手动 Listen 再交给 Server.Serve，而不是直接用 ListenAndServe。
	// 原因：端口被占用这类错误应该在这里同步返回（属于启动失败），
	// 而不是等到 goroutine 里才暴露——否则调用方拿到的是一个已经"启动成功"
	// 但实际没在监听的进程。
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Addr, err)
	}

	// 打开注册表。失败就直接返回：数据目录不可用是配置问题，
	// 带着一个空注册表跑起来只会让后面的安装操作莫名其妙地失败。
	// 默认落在工作目录下的 .truss：可见、可整体删除、不依赖 AppData 权限。
	dataDir := cfg.DataDir
	if dataDir == "" {
		dataDir = filepath.Join(".", ".truss")
	}
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}
	reg, err := registry.Open(dataDir)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %w", err)
	}
	slog.Info("registry opened", "root", dataDir, "installed", len(reg.List()))

	// 日志按启动时间分组；每条事件即写即刷（见 internal/logging 的说明）。
	// meta 里记一份插件快照：崩溃后回看"当时装了什么"，比事后猜有用。
	snapshot := make([]map[string]any, 0)
	for _, rec := range reg.List() {
		snapshot = append(snapshot, map[string]any{
			"id": rec.ID, "name": rec.Name, "version": rec.Version,
		})
	}
	lg, err := logging.Open(filepath.Join(dataDir, ".log"), map[string]any{
		"version": cfg.Version,
		"addr":    cfg.Addr,
		"plugins": snapshot,
	})
	if err != nil {
		return fmt.Errorf("打开日志失败: %w", err)
	}
	defer func() { _ = lg.Close() }()
	lg.Info("app.started", map[string]any{"addr": cfg.Addr, "version": cfg.Version})

	// 宿主令牌：插件用 X-Truss-Token 证明自己是框架启动的那个进程。
	//
	// 管理员令牌另外生成并落盘：安装/卸载端点需要它，而它没有别的下发渠道
	// （插件拿到的是各自的能力令牌）。文件权限 0600，只在同一用户下可读。
	token := newToken()
	adminTokenPath := filepath.Join(dataDir, "admin.token")
	if err := os.WriteFile(adminTokenPath, []byte(token), 0o600); err != nil {
		return fmt.Errorf("写管理员令牌失败: %w", err)
	}
	lg.Info("admin.token", map[string]any{"path": adminTokenPath})

	// 已安装插件 → 清单、数据目录、产物目录。
	manifests, dirs, pluginDirs, err := loadInstalled(reg)
	if err != nil {
		return fmt.Errorf("读取已安装插件失败: %w", err)
	}

	// dataRoot 必须是单参数闭包：capability 不认识 publisher/name 的拼法。
	// 注意：按插件名索引，同名不同 publisher 会撞车（v1 接受，安装前会校验）。
	dataRoot := func(plugin string) (string, error) {
		d, ok := dirs[plugin]
		if !ok {
			return "", fmt.Errorf("未知插件 %q", plugin)
		}
		return d, nil
	}

	hostAddr := ln.Addr().String()

	// 每个插件一个独立令牌：插件调用宿主时用它标识身份（CR-027），
	// 宿主调用插件时也用它证明来源（CR-031）。
	pluginTokens := make(map[string]string, len(manifests))
	tokenToPlugin := make(map[string]string, len(manifests))

	factory := func(m *manifest.Manifest) (runtime.Runtime, error) {
		name := m.Declared.Name
		pt := newToken()
		pluginTokens[name] = pt
		tokenToPlugin[pt] = name

		return runtime.NewExecFromManifest(m,
			runtime.WithWorkDir(pluginDirs[name], dirs[name]),
			runtime.WithToken(pt),
			runtime.WithEnv(
				"TRUSS_HOST_ADDR="+hostAddr,
				"TRUSS_HOST_TOKEN="+pt,
			),
		)
	}

	sched, err := scheduler.New(manifests, factory, scheduler.WithContinueOnError())
	if err != nil {
		return fmt.Errorf("构造调度器失败: %w", err)
	}
	// 插件的启动放在 HTTP 服务开始监听之后（见下方）：
	// 启动钩子会回调宿主的能力接口，监听没起来时回调必然失败。

	store := &loggedStore{reg: reg, lg: lg, sched: sched}

	capDeps := httpapi.CapabilityDeps{
		Host:    capability.NewHost(capability.NewPolicy(manifests), dataRoot),
		Token:   token,
		Plugins: tokenToPlugin,
		Log:     lg.Info,
	}

	srv := &http.Server{
		Handler: withLogging(lg, newHandler(cfg.Version, store, capDeps)),

		// 防慢速攻击（Slowloris）：客户端只发一半请求头就挂着不动，
		// 不设超时会让连接永久占用 goroutine。
		ReadHeaderTimeout: 5 * time.Second,

		// ReadTimeout 覆盖「读完整个请求体」的耗时：1 MiB 的清单集合在
		// 慢网络下也不该拖过 30 秒。
		ReadTimeout: 30 * time.Second,

		// WriteTimeout 给 /v1/repair 留足时间：它是 CPU 密集操作，
		// 大图上的贪心 + 前瞻可能跑几百毫秒，但不应无限期占用连接。
		WriteTimeout: 60 * time.Second,

		// IdleTimeout 控制 keep-alive 空闲连接，避免大量闲置连接堆积。
		IdleTimeout: 120 * time.Second,

		// 限制请求头大小，避免超大 header 占内存。
		MaxHeaderBytes: 64 << 10,
	}

	slog.Info("truss started", "addr", ln.Addr().String(), "version", cfg.Version)

	// Serve 会一直阻塞，所以放到 goroutine 里。
	// 缓冲为 1 是必要的：即使主流程已经因 ctx 取消而返回，
	// 这个 goroutine 也不会因为没人接收而永久阻塞（goroutine 泄漏）。
	serveErr := make(chan error, 1)
	go func() {
		// Serve 在正常 Shutdown 时会返回 http.ErrServerClosed，
		// 那是预期行为，不是错误，必须过滤掉。
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	// 服务已经在监听，现在启动插件：它们的启动钩子会回调能力接口。
	if err := sched.Start(ctx); err != nil {
		// 单个插件失败不阻断框架启动：标记失败、留日志、继续服务。
		// 本地软件里，一个插件坏了不该让整个框架起不来。
		lg.Error("plugin.start.failed", map[string]any{"error": err.Error()})
		slog.Warn("部分插件启动失败", "error", err)
	}
	defer func() { _ = sched.Stop(context.WithoutCancel(ctx)) }()

	// 两条退出路径：服务自己挂了，或者外部要求停止。
	// 用 select 同时等这两件事，谁先来就走谁。
	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// 优雅关闭：给正在处理的请求留时间处理完。
	// 用独立的 context（Background）而不是原来的 ctx——
	// 因为原 ctx 此时已经取消了，拿它做超时会立刻 expire。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	slog.Info("truss stopped")
	return nil
}

// newHandler 构造整个 HTTP 处理链。
//
// 单独抽成一个函数，是为了以后加中间件（访问日志、鉴权、panic 恢复）
// 时有唯一的落点，而不是散落在 Run 里。
func newHandler(version string, store httpapi.PluginStore, caps httpapi.CapabilityDeps) http.Handler {
	return httpapi.NewRouter(version, httpapi.WithStore(store), httpapi.WithCapability(caps))
}

// newToken 生成宿主令牌。
func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// 极端情况下退回时间戳：宁可令牌可预测，也不让框架起不来。
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// loadInstalled 读出全部已安装插件，并建立 名称 → 数据/产物目录 的映射。
func loadInstalled(reg *registry.Registry) (
	[]*manifest.Manifest, map[string]string, map[string]string, error,
) {
	recs := reg.List()
	manifests := make([]*manifest.Manifest, 0, len(recs))
	dirs := make(map[string]string, len(recs))
	pluginDirs := make(map[string]string, len(recs))

	for _, rec := range recs {
		var m manifest.Manifest
		if err := json.Unmarshal(rec.Manifest, &m); err != nil {
			return nil, nil, nil, fmt.Errorf("清单 %s 损坏: %w", rec.ID, err)
		}
		manifests = append(manifests, &m)
		dirs[rec.Name] = reg.DataDir(rec)
		pluginDirs[rec.Name] = filepath.Join(reg.Root(), ".plugin", rec.Dir)
	}
	return manifests, dirs, pluginDirs, nil
}

// loggedStore 在注册表外面包一层事件记录。
//
// 用装饰器而不是让 registry 依赖 logging：注册表是纯存储，不该知道日志长什么样；
// 这样也让 registry 的测试不需要准备日志目录。
type loggedStore struct {
	reg   *registry.Registry
	lg    *logging.Logger
	sched *scheduler.Scheduler
}

func (s *loggedStore) List() []registry.Record { return s.reg.List() }

func (s *loggedStore) InstallZip(raw []byte) ([]registry.Record, error) {
	recs, err := s.reg.InstallZip(raw)
	if err != nil {
		s.lg.Error("plugin.install.failed", map[string]any{"error": err.Error()})
		return nil, err
	}
	for _, rec := range recs {
		s.lg.Info("plugin.installed", map[string]any{
			"id": rec.ID, "name": rec.Name, "version": rec.Version, "hash": rec.Hash,
		})
	}
	return recs, nil
}

func (s *loggedStore) Uninstall(id string) error {
	// 先停插件：产物 exe 被运行中的进程占用时，删除会失败。
	if s.sched != nil {
		for _, rec := range s.reg.List() {
			if rec.ID == id {
				_ = s.sched.StopOne(context.WithoutCancel(context.Background()), manifest.NodeID(rec.Name, rec.Version))
			}
		}
	}

	if err := s.reg.Uninstall(id); err != nil {
		s.lg.Error("plugin.uninstall.failed", map[string]any{"id": id, "error": err.Error()})
		return err
	}
	s.lg.Info("plugin.uninstalled", map[string]any{"id": id})
	return nil
}

// withLogging 记录每个请求，并在 panic 时写崩溃现场。
//
// 放在最外层而不是 httpapi 里：这一层能看到"所有"请求，包括将来可能加进来的
// 静态资源与 SSE；而 httpapi 只该关心业务路由。
func withLogging(l *logging.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		defer func() {
			if v := recover(); v != nil {
				_ = l.Crash(v, debug.Stack())
				l.Error("http.panic", map[string]any{"method": r.Method, "path": r.URL.Path})
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			l.Info("http.request", map[string]any{
				"method": r.Method,
				"path":   r.URL.Path,
				"ms":     time.Since(start).Milliseconds(),
			})
		}()

		next.ServeHTTP(w, r)
	})
}
