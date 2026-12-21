// Package app 是组装点（composition root），负责把各子系统拼起来并管理进程生命周期。
//
// 依赖方向是单向的：
//
//	cmd/truss → app → {httpapi, gate, repair, scheduler, runtime}
//
// 图中包含 registry / bus / scheduler / runtime / httpapi / gate / repair 等子系统；
// 它们都由 app 组装，仍保持"只有 app 认识所有子系统"。
//
// 任何子系统都不应该反过来 import app。这条规则保证了 app 可以随时重写
// 组装逻辑，而不会牵连底层实现。
//
// 本文件（app.go）：组装点：注册表、日志、调度器、能力网关与 HTTP 生命周期。
//
// truss: v2.0.0-alpha
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/logging"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/scheduler"
	"github.com/TimeOoout/truss/twc/workspace"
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
	// 为空时用工作目录下的 .truss（见下方 ResolveDataDir）。
	DataDir string

	// IdleTimeout 是打开插件的空闲回收阈值；0 关闭。
	IdleTimeout time.Duration
	// OnReady 在监听地址确定后调用（真实 addr 可能因端口占用 fallback；CR-247）。
	OnReady func(addr string)
}

// Run 启动框架，阻塞直到 ctx 被取消或发生不可恢复的错误。
//
// 返回 nil 表示正常退出（收到了取消信号）；返回 error 表示启动失败
// 或运行期出现致命错误。
func Run(ctx context.Context, cfg Config) error {
	// 让我们可以响应 /v1/admin/stop 的优雅停止请求（CR-287）。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// 数据目录先解析：单实例锁按它来，端口回退与它无关。
	// 默认落在 exe 同级的 .truss：全局插件服务可跨项目共享，不污染项目目录。
	dataDir := cfg.DataDir
	if dataDir == "" {
		if exe, err := os.Executable(); err == nil {
			dataDir = filepath.Join(filepath.Dir(exe), ".truss")
		} else {
			dataDir = filepath.Join(".", ".truss")
		}
	}
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}

	// 单实例锁：两个进程写同一个 index.json 会互相覆盖
	//（IDE 里跑着一个、命令行又起一个，就是这种场面）。
	unlock, err := lockDataDir(dataDir)
	if err != nil {
		return err
	}
	defer unlock()

	// 端口被占用时自动顺延：本地工具不该因为"上次没退干净"就起不来。
	ln, addr, err := listenWithFallback(cfg.Addr)
	if err != nil {
		return err
	}
	if addr != cfg.Addr {
		slog.Warn("端口被占用，已自动顺延", "want", cfg.Addr, "actual", addr)
	}
	if cfg.OnReady != nil {
		cfg.OnReady(addr)
	}

	// 打开注册表。失败就直接返回：数据目录不可用是配置问题，
	// 带着一个空注册表跑起来只会让后面的安装操作莫名其妙地失败。
	reg, err := registry.Open(dataDir)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %w", err)
	}
	// 写索引时用的版本：从 main.version（-ldflags）经 Config 传到这。
	reg.SetVersion(cfg.Version)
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

	// 工作区（M20）：优先使用从当前目录向上找到的 truss.workspace/；
	// 找不到则使用与数据目录同级的默认 workspace/（首次启动创建）。
	wsCfgDir, wsCreated, err := prepareWorkspace(dataDir)
	if err != nil {
		return fmt.Errorf("准备工作区失败: %w", err)
	}
	lg.Info("workspace.ready", map[string]any{"config": wsCfgDir, "created": wsCreated})
	wsShared := workspace.SharedDir(wsCfgDir)
	wsSpec, err := loadWorkspaceSpec(wsCfgDir)
	if err != nil {
		return fmt.Errorf("读取工作区配置失败: %w", err)
	}
	projSpec, projRoot := loadActiveProject()

	// 宿主令牌：插件用 X-Truss-Token 证明自己是框架启动的那个进程。
	//
	// 管理员令牌另外生成并落盘：安装/卸载端点需要它，而它没有别的下发渠道
	// （插件拿到的是各自的能力令牌）。文件权限 0600；Windows 上 0600 只映射只读位，不是 ACL 隔离，
	// 不应据此声称同一用户外的进程读不到令牌（见 CONVENTIONS / 安全文档）。
	token, err := newToken()
	if err != nil {
		return fmt.Errorf("生成管理员令牌失败: %w", err)
	}
	adminTokenPath := filepath.Join(dataDir, "admin.token")
	if err := os.WriteFile(adminTokenPath, []byte(token), 0o600); err != nil {
		return fmt.Errorf("写管理员令牌失败: %w", err)
	}
	// WriteFile 不会收紧已存在文件的权限，旧文件可能是 0644（CR-052）。
	if err := os.Chmod(adminTokenPath, 0o600); err != nil {
		return fmt.Errorf("设置管理员令牌权限失败: %w", err)
	}
	lg.Info("admin.token", map[string]any{"path": adminTokenPath})
	approvalToken, err := newToken()
	if err != nil {
		return fmt.Errorf("生成人类审批凭据失败: %w", err)
	}
	approvalTokenPath := filepath.Join(dataDir, "approval.token")
	if err := os.WriteFile(approvalTokenPath, []byte(approvalToken), 0o600); err != nil {
		return fmt.Errorf("写人类审批凭据失败: %w", err)
	}
	if err := os.Chmod(approvalTokenPath, 0o600); err != nil {
		return fmt.Errorf("设置人类审批凭据权限失败: %w", err)
	}

	hostAddr := ln.Addr().String()

	// 清单、能力策略、令牌映射、调度器都随安装/卸载变化（CR-051），
	// 统一交给 stack 管理；这里先加载一次。
	st := newStack(reg, hostAddr, lg.Info)
	st.dataDir = dataDir
	tcRoot := os.Getenv("TRUSS_TOOLCHAIN_DIR")
	if tcRoot == "" {
		tcRoot = filepath.Join(dataDir, ".toolchain")
	}
	st.toolchainRoot = tcRoot
	st.workspaceShared = wsShared
	st.ws = wsSpec
	st.proj = projSpec
	st.projectRoot = projRoot
	approvalEnabled := false
	approver := "human"
	if projSpec != nil && projSpec.Approvals != nil {
		approvalEnabled = projSpec.Approvals.Enabled
		if projSpec.Approvals.Approver != "" {
			approver = projSpec.Approvals.Approver
		}
	}
	st.approvals = capability.NewApprovalManager(approvalEnabled, approver, 10*time.Minute, capability.WithApprovalAudit(lg.Info))
	st.idleTimeout = cfg.IdleTimeout
	if err := st.load(ctx); err != nil {
		return err
	}

	// 只在真的要删旧版本目录前停进程：被拒绝的安装不该打断正在运行的插件（CR-090）。
	reg.SetBeforeRemove(func() { st.stopAll(context.Background()) })

	store := &loggedStore{reg: reg, lg: lg, st: st}

	capDeps := httpapi.CapabilityDeps{
		Host:                   hostProxy{st},
		Token:                  token,
		PluginsFn:              st.pluginsNow,
		Log:                    lg.Info,
		CallPlugin:             st.callPlugin,
		BusPublish:             st.busPublish,
		BusSubscribe:           st.busSubscribe,
		Approvals:              st.approvals,
		EnsureProjectApprovals: st.ensureProjectApprovals,
		ProjectTokenDir:        st.projectDirForToken,
		AuthorizeProjectRun:    st.authorizeProjectRun,
		HostForToken:           st.hostForPluginToken,
		CallPluginForToken:     st.callPluginForToken,
		BusPublishForToken:     st.busPublishForToken,
		BusSubscribeForToken:   st.busSubscribeForToken,
		ApprovalToken:          approvalToken,
		ListRunsForProject:     st.listRunsForProject,
		GetRunForProject:       st.getRunForProject,
	}
	st.capDeps = capDeps

	// 最近事件：演示页读 capability.call 用（只读内存环形缓冲）。
	logsFn := func(n int) []httpapi.LogEntry {
		events := lg.Recent(n)
		out := make([]httpapi.LogEntry, 0, len(events))
		for _, ev := range events {
			out = append(out, httpapi.LogEntry{
				TS: ev.TS.Format("15:04:05.000"), Level: ev.Level, Name: ev.Name, Fields: ev.Fields,
			})
		}
		return out
	}

	// 把调度器状态翻译成 HTTP 的稳定形状（CR-071）。
	statusFn := func() []httpapi.PluginStatus {
		var out []httpapi.PluginStatus
		for _, s := range st.statuses() {
			out = append(out, httpapi.PluginStatus{
				ID: s.ID, State: string(s.State), Layer: s.Layer, Error: s.Error,
			})
		}
		return out
	}

	srv := &http.Server{
		Handler: withLogging(lg, httpapi.LocalHostOnly(newHandler(cfg.Version, store, capDeps,
			httpapi.WithPluginStatus(statusFn),
			httpapi.WithLogs(logsFn),
			httpapi.WithDataDir(dataDir),
			httpapi.WithPluginOpener(st.open),
			httpapi.WithPluginCloser(st.close),
			httpapi.WithProjectRunner(st.runProjectWorkflow),
			httpapi.WithRunLister(func() (any, error) { return st.listRuns(), nil }),
			httpapi.WithRunGetter(func(id string) (any, error) { return st.getRun(id) }),
			httpapi.WithRunAnswerer(st.answerRun),
			httpapi.WithTWCPlanner(st.planTWCHTTP),
			httpapi.WithStopper(func(pid int) error {
				if pid != os.Getpid() {
					return fmt.Errorf("pid 不匹配")
				}
				cancel()
				return nil
			})))),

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

	// v2 按需启动（M21）：启动时不自动启动已安装插件；通过 /v1/plugins/{id}/open
	// 打开一个插件（含其硬依赖闭包）或由后续项目 workflow 调用。
	defer func() { st.stop(context.WithoutCancel(ctx)) }()
	if cfg.IdleTimeout > 0 {
		go func() {
			interval := cfg.IdleTimeout / 2
			if interval < time.Second {
				interval = time.Second
			}
			if interval > time.Minute {
				interval = time.Minute
			}
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if ids := st.reapIdle(ctx); len(ids) > 0 {
						lg.Info("plugin.idle.reclaimed", map[string]any{"plugins": ids})
					}
				}
			}
		}()
	}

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
func newHandler(version string, store httpapi.PluginStore, caps httpapi.CapabilityDeps, opts ...httpapi.Option) http.Handler {
	base := []httpapi.Option{httpapi.WithStore(store), httpapi.WithCapability(caps)}
	return httpapi.NewRouter(version, append(base, opts...)...)
}

// newToken 生成宿主令牌。
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// fail-closed（审计 B1）：令牌可预测等于没有鉴权，
		// 宁可启动失败，也不发一个弱令牌出去。
		return "", fmt.Errorf("读取系统随机源失败: %w", err)
	}
	return hex.EncodeToString(b), nil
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
		pluginBase := filepath.Join(reg.Root(), ".plugin", rec.Dir)
		if rec.Hash != "" {
			raw, herr := os.ReadFile(filepath.Join(pluginBase, rec.Entry))
			if herr != nil {
				return nil, nil, nil, fmt.Errorf("读取已安装产物 %s 失败: %w", rec.Name, herr)
			}
			sum := sha256.Sum256(raw)
			if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, rec.Hash) {
				return nil, nil, nil, fmt.Errorf("已安装产物 %s 哈希不匹配（可能被替换）: got %s want %s", rec.Name, got, rec.Hash)
			}
		}
		for name, want := range rec.FileHashes {
			raw, herr := os.ReadFile(filepath.Join(pluginBase, name))
			if herr != nil {
				return nil, nil, nil, fmt.Errorf("读取已安装文件 %s/%s 失败: %w", rec.Name, name, herr)
			}
			sum := sha256.Sum256(raw)
			if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, want) {
				return nil, nil, nil, fmt.Errorf("已安装文件 %s/%s 哈希不匹配（可能被替换）", rec.Name, name)
			}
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
	reg *registry.Registry
	lg  *logging.Logger
	st  *stack

	// actMu 保护 actErr：并发安装时最后一次激活结果会被读到（CR-071）。
	actMu  sync.Mutex
	actErr error
}

// LastActivation 返回最近一次安装/卸载后的激活结果。
func (s *loggedStore) LastActivation() error {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	return s.actErr
}

func (s *loggedStore) setActivation(err error) {
	s.actMu.Lock()
	s.actErr = err
	s.actMu.Unlock()
}

func (s *loggedStore) List() []registry.Record { return s.reg.List() }

// UninstallPurge 供页面上的"同时删除数据"走这条。
func (s *loggedStore) UninstallPurge(id string) error {
	s.stopPlugin(id)
	if err := s.reg.UninstallPurge(id); err != nil {
		s.lg.Error("plugin.purge.failed", map[string]any{"id": id, "error": err.Error()})
		return err
	}
	s.lg.Info("plugin.purged", map[string]any{"id": id})
	if err := s.st.reload(context.WithoutCancel(context.Background())); err != nil {
		s.lg.Error("plugin.deactivate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	}
	return nil
}

// ManifestJSON 供演示页查看插件清单原文。
func (s *loggedStore) ManifestJSON(id string) ([]byte, error) { return s.reg.ManifestJSON(id) }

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
	// 装完立刻重建运行时：新插件要能启动、能力要生效（CR-051）。
	if err := s.st.reload(context.WithoutCancel(context.Background())); err != nil {
		s.lg.Error("plugin.activate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	} else {
		s.setActivation(nil)
	}
	return recs, nil
}

// stopPlugin 按安装 ID 停掉实例：产物 exe 被占用时删除会失败。
func (s *loggedStore) stopPlugin(id string) {
	if s.st == nil {
		return
	}
	// CR-286：卸载/升级失败时旧 runtime/token 也不能继续被视为 fresh。
	s.st.invalidateProjectRuntimes()
	var schedulers []*scheduler.Scheduler
	if sched := s.st.schedNow(); sched != nil {
		schedulers = append(schedulers, sched)
	}
	for _, rt := range s.st.runtimeStacks() {
		if rs := rt.schedNow(); rs != nil {
			schedulers = append(schedulers, rs)
		}
	}
	for _, rec := range s.reg.List() {
		if rec.ID == id {
			for _, sched := range schedulers {
				_ = sched.StopOne(context.WithoutCancel(context.Background()), manifest.NodeID(rec.Name, rec.Version))
			}
		}
	}
}

func (s *loggedStore) Uninstall(id string) error {
	s.stopPlugin(id)

	if err := s.reg.Uninstall(id); err != nil {
		s.lg.Error("plugin.uninstall.failed", map[string]any{"id": id, "error": err.Error()})
		return err
	}
	s.lg.Info("plugin.uninstalled", map[string]any{"id": id})
	// 卸载后重建：撤销旧令牌、移除能力授权（CR-051）。
	if err := s.st.reload(context.WithoutCancel(context.Background())); err != nil {
		s.lg.Error("plugin.deactivate.failed", map[string]any{"error": err.Error()})
		s.setActivation(err)
	} else {
		s.setActivation(nil)
	}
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
