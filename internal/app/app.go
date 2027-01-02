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
// truss: v2.7.11-alpha
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/datadir"
	"github.com/TimeOoout/truss/internal/services/goalservice"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/internal/support/logging"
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
	// OnReady 在监听地址确定且宿主日志打开后调用（真实 addr 可能因端口占用 fallback；
	// CR-247）。返回的 error 会写入宿主日志（如实例注册失败），不影响宿主继续运行。
	OnReady func(addr string) error

	// BuiltinBundleIDs / BuiltinBundleZip 由单 exe CLI 注入第一方内嵌插件包，
	// 供工作台插件管理的内嵌安装入口使用（命令包 main 负责打包实现）。
	BuiltinBundleIDs []string
	BuiltinBundleZip func(id string) ([]byte, error)

	// RequireLocalAuth 为 true 时禁用本机免登录（0117）：
	// 即使工作台/插件 UI 经回环直连，也要求原有登录/ticket 会话流程。
	// 默认 false；由 `truss serve -require-local-auth` 透传（含 -daemon）。
	RequireLocalAuth bool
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
	// 010/012：拿锁/监听前先预检并尽量自保自有 dataDir 的权限；只动这个目录树。
	if repaired, derr := datadir.Ensure(dataDir); derr != nil {
		return derr
	} else if repaired {
		slog.Info("datadir.permissions.repaired", "root", dataDir)
	}
	if err := datadir.Preflight(dataDir); err != nil {
		return err
	}
	// 单实例锁：两个进程写同一个 index.json 会互相覆盖
	//（IDE 里跑着一个、命令行又起一个，就是这种场面）。
	unlock, err := host.LockDataDir(dataDir)
	if err != nil {
		return datadir.AddHint(err, dataDir)
	}
	defer unlock()
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered > 0 {
		slog.Info("runs.recovered", "count", recovered)
	}
	// CR-391：run 恢复之后再对账 running goal，避免 goal 停留在崩溃前的 round/run 绑定上。
	goalRecovery := goalservice.RecoverActive(dataDir, time.Now().UTC())
	slog.Info("goals.recovered", "count", goalRecovery.Recovered, "blocked", goalRecovery.Blocked, "roundsClosed", goalRecovery.RoundsClosed)
	for _, issue := range goalRecovery.Issues {
		slog.Warn("goals.recovery.issue", "detail", issue)
	}

	// 端口被占用时自动顺延：本地工具不该因为"上次没退干净"就起不来。
	ln, addr, err := host.ListenWithFallback(cfg.Addr)
	if err != nil {
		return err
	}
	if addr != cfg.Addr {
		slog.Warn("端口被占用，已自动顺延", "want", cfg.Addr, "actual", addr)
	}
	// 打开注册表。失败就直接返回：数据目录不可用是配置问题，
	// 带着一个空注册表跑起来只会让后面的安装操作莫名其妙地失败。
	reg, err := registry.Open(dataDir, registry.WithVersion(cfg.Version))
	if err != nil {
		return datadir.AddHint(fmt.Errorf("打开注册表失败: %w", err), dataDir)
	}
	// 写索引时用的版本：从 main.version（-ldflags）经 Config 传到这。
	reg.SetVersion(cfg.Version)
	if rec := reg.Recovery(); rec.Rebuilt || len(rec.Skipped) > 0 {
		if rec.Rebuilt {
			slog.Info("registry.recovered", "root", dataDir, "recovered", rec.Recovered, "skipped", len(rec.Skipped))
		}
		for _, issue := range rec.Skipped {
			slog.Warn("registry.recovery.skipped", "path", issue.Path, "reason", issue.Reason)
		}
	}
	slog.Info("registry opened", "root", dataDir, "installed", len(reg.List()))

	// 日志按启动时间分组；每条事件即写即刷（见 internal/support/logging 的说明）。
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
		return datadir.AddHint(fmt.Errorf("打开日志失败: %w", err), dataDir)
	}
	defer func() { _ = lg.Close() }()
	lg.Info("app.started", map[string]any{"addr": cfg.Addr, "version": cfg.Version})
	if cfg.OnReady != nil {
		// 就绪回调放在日志打开之后，实例注册等失败才能进宿主日志（0109 / ISS-019）。
		if readyErr := cfg.OnReady(addr); readyErr != nil {
			lg.Error("host.ready.failed", map[string]any{"error": readyErr.Error()})
		}
	}

	// 宿主令牌：插件用 X-Truss-Token 证明自己是框架启动的那个进程。
	//
	// 管理员令牌另外生成并落盘：安装/卸载端点需要它，而它没有别的下发渠道
	// （插件拿到的是各自的能力令牌）。文件权限 0600；Windows 上 0600 只映射只读位，不是 ACL 隔离，
	// 不应据此声称同一用户外的进程读不到令牌（见 CONVENTIONS / 安全文档）。
	adminTokenPath := filepath.Join(dataDir, "admin.token")
	token, err := ensureAdminToken(adminTokenPath)
	if err != nil {
		return datadir.AddHint(err, dataDir)
	}
	lg.Info("admin.token", map[string]any{"path": adminTokenPath})
	approvalToken, err := host.NewToken()
	if err != nil {
		return fmt.Errorf("生成人类审批凭据失败: %w", err)
	}
	approvalTokenPath := filepath.Join(dataDir, "approval.token")
	if err := os.WriteFile(approvalTokenPath, []byte(approvalToken), 0o600); err != nil {
		return datadir.AddHint(fmt.Errorf("写人类审批凭据失败: %w", err), dataDir)
	}
	if err := os.Chmod(approvalTokenPath, 0o600); err != nil {
		return datadir.AddHint(fmt.Errorf("设置人类审批凭据权限失败: %w", err), dataDir)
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
	st.idleTimeout = cfg.IdleTimeout

	capDeps := httpapi.CapabilityDeps{
		Host:                   hostProxy{st},
		Token:                  token,
		PluginsFn:              st.pluginsNow,
		Log:                    lg.Info,
		CallPlugin:             st.callPlugin,
		BusPublish:             st.busPublish,
		BusSubscribe:           st.busSubscribe,
		EnsureProjectApprovals: st.ensureProjectApprovals,
		ProjectTokenDir:        st.projectDirForToken,
		AuthorizeProjectRun:    st.authorizeProjectRun,
		AuthorizeRunProject:    st.authorizeRunProject,
		EnsureProjectToken:     st.ensureProjectTokenForDir,
		ListProjects:           st.listAdminProjects,
		UnregisterProject:      st.unregisterProject,
		HostForToken:           st.hostForPluginToken,
		CallPluginForToken:     st.callPluginForToken,
		BusPublishForToken:     st.busPublishForToken,
		BusSubscribeForToken:   st.busSubscribeForToken,
		ApprovalToken:          approvalToken,
		ListRunsForProject:     st.listRunsForProject,
		GetRunForProject:       st.getRunForProject,
	}
	st.capDeps = capDeps

	if err := st.load(ctx); err != nil {
		return err
	}

	// 只在真的要删旧版本目录前停进程：被拒绝的安装不该打断正在运行的插件（CR-090）。
	reg.SetBeforeRemove(func() { st.stopAll(context.Background()) })

	store := host.NewLoggedStore(reg, lg, st.reload, st.stopInstalledRecord)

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
	// 工作台专用日志源：在 http.request 轮询洪水下仍保留非 HTTP 真实事件（0117）。
	// /v1/logs 与 CLI 仍走上面的 logsFn 与日志文件，语义不变。
	wbLogsFn := workbenchLogsFn(lg)

	// 把调度器状态翻译成 HTTP 的稳定形状（CR-071）。
	statusFn := func() []httpapi.PluginStatus {
		var out []httpapi.PluginStatus
		for _, s := range st.statuses() {
			out = append(out, httpapi.PluginStatus{
				ID: s.ID, State: string(s.State), Layer: s.Layer, Error: s.Error, Note: s.Note,
			})
		}
		return out
	}

	srv := host.NewHTTPServer(host.WithLogging(lg, httpapi.LocalHostOnly(newHandler(cfg.Version, store, capDeps,
		httpapi.WithRequireLocalAuth(cfg.RequireLocalAuth),
		httpapi.WithPluginStatus(statusFn),
		httpapi.WithLogs(logsFn),
		httpapi.WithDataDir(dataDir),
		httpapi.WithPluginOpener(st.open),
		httpapi.WithPluginCloser(st.close),
		httpapi.WithProjectRunner(st.runProjectWorkflow),
		httpapi.WithProjectAsyncRunner(st.startProjectWorkflowAsync),
		httpapi.WithProjectRoundAction(st.projectRoundAction),
		httpapi.WithProjectGoalAction(st.projectGoalAction),
		httpapi.WithStandaloneCall(st.callStandalonePlugin),
		httpapi.WithPluginUI(httpapi.PluginUIDeps{
			Info: st.pluginUIInfo, Asset: st.pluginUIAsset, Instances: st.pluginUIInstances,
			Call: st.callUIPlugin, Calls: st.listPluginUICalls,
		}),
		httpapi.WithWorkbench(httpapi.WorkbenchDeps{
			DataDir: dataDir, Snapshot: st.workbenchSnapshot,
			Logs:           wbLogsFn,
			BuiltinBundles: cfg.BuiltinBundleIDs, BuiltinZip: cfg.BuiltinBundleZip,
			HooksGet: st.workbenchHooks,
			HooksSave: func(scope, projectID string, prompts map[string]string) (any, error) {
				return st.saveWorkbenchHooks(scope, projectID, prompts)
			},
			HooksReset: st.resetWorkbenchHooks,
		}),
		httpapi.WithRunLister(func() (any, error) { return st.listRuns(), nil }),
		httpapi.WithRunGetter(func(id string) (any, error) { return st.getRun(id) }),
		httpapi.WithRunAnswerer(st.answerRun),
		httpapi.WithRunCanceller(st.cancelRun),
		httpapi.WithTWCPlanner(st.planTWCHTTP),
		httpapi.WithStopper(func(pid int) error {
			if pid != os.Getpid() {
				return fmt.Errorf("pid 不匹配")
			}
			cancel()
			return nil
		})))))

	slog.Info("truss started", "addr", ln.Addr().String(), "version", cfg.Version)

	// v2 按需启动（M21）：启动时不自动启动已安装插件；通过 /v1/plugins/{id}/open
	// 打开一个插件（含其硬依赖闭包）或由后续项目 workflow 调用。
	defer func() { st.stop(context.WithoutCancel(ctx)) }()
	return host.ServeHTTP(ctx, srv, ln, cfg.IdleTimeout, st.reapIdle, lg.Info)
}

// newHandler 构造整个 HTTP 处理链。
//
// 单独抽成一个函数，是为了以后加中间件（访问日志、鉴权、panic 恢复）
// 时有唯一的落点，而不是散落在 Run 里。
func newHandler(version string, store httpapi.PluginStore, caps httpapi.CapabilityDeps, opts ...httpapi.Option) http.Handler {
	base := []httpapi.Option{httpapi.WithStore(store), httpapi.WithCapability(caps)}
	return httpapi.NewRouter(version, append(base, opts...)...)
}
