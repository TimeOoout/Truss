// Package httpapi 只负责 HTTP 编解码与路由分发，不承载任何业务逻辑。
//
// 这是 CONVENTIONS.md 里定下的第三条纪律：handler 只做「解码 → 调用 → 编码」，
// 业务规则一律下沉到 internal/contract/gate、internal/contract/repair 等包。
//
// v1 使用标准库 net/http 而不是 Web 框架：本服务的路由只有 4 个、流量来自本机界面
// （当前是内嵌演示页，M16 会换成官方 UI），框架带来的路由性能优势在这里毫无意义，
// 却会引入 HTTP/3、BSON、validator 等一整套用不到的依赖（实测让二进制从 8 MB 涨到 14 MB）。
//
// 本文件（router.go）：HTTP 路由注册与依赖注入，不含业务逻辑。
//
// truss: v2.7.11-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/TimeOoout/truss/internal/services/plugincatalog"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/twc/planner"
)

// Option 是路由的可选依赖。
//
// 用可变参数而不是在签名里加参数：现有调用方（测试、演示）不用改，
// 将来接入更多子系统时也不会让 NewRouter 变成一长串未知参数。
type Option func(*routerDeps)

type routerDeps struct {
	version string
	dataDir string
	// plugins 返回已安装插件；为 nil 时 /v1/plugins 返回空列表。
	plugins func() []registry.Record

	// store 支持安装/卸载；为 nil 时相关端点返回 503。
	store PluginStore

	// capability 是能力网关依赖；为 nil 时 /v1/capability 返回 503。
	capability CapabilityDeps

	// status 返回插件运行状态；为 nil 时 /v1/plugins/status 返回 503。
	status func() []PluginStatus

	// logs 返回最近事件；为 nil 时 /v1/logs 返回 503。
	logs func(int) []LogEntry

	// open 按需打开插件（启动依赖闭包）；为 nil 时 open 端点返回 503。
	open func(context.Context, string) error

	// close 关闭插件（连同依赖它的 running 插件）；为 nil 时 close 端点返回 503。
	close func(context.Context, string) error

	// runProject 执行项目 workflow；为 nil 时端点返回 503。
	runProject      func(context.Context, string, string) (any, error)
	runProjectAsync func(context.Context, string, string) (any, error)
	roundAction     func(context.Context, string, map[string]any) (any, error)
	goalAction      func(context.Context, string, map[string]any) (any, error)
	standaloneCall  func(context.Context, string, string, json.RawMessage) (any, error)
	pluginUI        *PluginUIDeps
	workbench       *WorkbenchDeps

	// requireLocalAuth 为 true 时禁用本机免登录（0117 -require-local-auth）。
	requireLocalAuth bool

	// listRuns / getRun 返回工作流运行历史（可为 nil → 503）。
	listRuns  func() (any, error)
	getRun    func(string) (any, error)
	answerRun func(string, string, string) error
	cancelRun func(string) error

	// planTWC 是 TWC planner 的 HTTP 入口动作（provider 显式传入）；nil → 503。
	planTWC func(context.Context, string, planner.Request, bool, string) (any, error)
	// stop 是 host admin 校验 pid 后请求优雅停止宿主的回调（CR-287）。
	stop func(pid int) error
}

// WithRunLister 注入运行历史列表来源。
func WithRunLister(fn func() (any, error)) Option {
	return func(d *routerDeps) { d.listRuns = fn }
}

// WithRunGetter 注入单个运行记录来源。
func WithRunGetter(fn func(string) (any, error)) Option {
	return func(d *routerDeps) { d.getRun = fn }
}

// WithRunAnswerer 注入向等待中的 run 写入 decision 答案的动作。
func WithRunAnswerer(fn func(string, string, string) error) Option {
	return func(d *routerDeps) { d.answerRun = fn }
}

// WithRunCanceller injects cancellation of an active workflow run by id.
func WithRunCanceller(fn func(string) error) Option {
	return func(d *routerDeps) { d.cancelRun = fn }
}

// WithTWCPlanner 注入 TWC planner HTTP 入口的动作。
func WithTWCPlanner(fn func(context.Context, string, planner.Request, bool, string) (any, error)) Option {
	return func(d *routerDeps) { d.planTWC = fn }
}

func WithStopper(fn func(pid int) error) Option {
	return func(d *routerDeps) { d.stop = fn }
}

// WithProjectRunner 注入项目工作流执行动作。
func WithProjectRunner(fn func(context.Context, string, string) (any, error)) Option {
	return func(d *routerDeps) { d.runProject = fn }
}

func WithProjectAsyncRunner(fn func(context.Context, string, string) (any, error)) Option {
	return func(d *routerDeps) { d.runProjectAsync = fn }
}

func WithProjectRoundAction(fn func(context.Context, string, map[string]any) (any, error)) Option {
	return func(d *routerDeps) { d.roundAction = fn }
}

func WithProjectGoalAction(fn func(context.Context, string, map[string]any) (any, error)) Option {
	return func(d *routerDeps) { d.goalAction = fn }
}

// WithStandaloneCall injects the project-less plugin direct-call action (0089).
func WithStandaloneCall(fn func(context.Context, string, string, json.RawMessage) (any, error)) Option {
	return func(d *routerDeps) { d.standaloneCall = fn }
}

// WithPluginCloser 注入关闭插件（连同依赖它的 running 插件）的动作。
func WithPluginCloser(fn func(context.Context, string) error) Option {
	return func(d *routerDeps) { d.close = fn }
}

// WithPluginOpener 注入按需打开插件（含依赖闭包）的动作。
func WithPluginOpener(fn func(context.Context, string) error) Option {
	return func(d *routerDeps) { d.open = fn }
}

// WithLogs 注入日志来源。
func WithLogs(fn func(int) []LogEntry) Option {
	return func(d *routerDeps) { d.logs = fn }
}

// WithPluginStatus 注入运行状态来源。
func WithPluginStatus(fn func() []PluginStatus) Option {
	return func(d *routerDeps) { d.status = fn }
}

// WithPluginLister 注入插件列表来源（通常是 registry.List）。
func WithPluginLister(fn func() []registry.Record) Option {
	return func(d *routerDeps) { d.plugins = fn }
}

// WithInsecureNoAuth 关闭鉴权，只用于测试与本地调试。
// 名字本身就说明它不安全——生产路径不要用它。
func WithInsecureNoAuth() Option {
	return func(d *routerDeps) { d.capability.Insecure = true }
}

// WithCapability 注入能力网关。
func WithCapability(deps CapabilityDeps) Option {
	return func(d *routerDeps) { d.capability = deps }
}

// WithDataDir 注入数据目录，用于演示页显示"东西存哪"。
func WithDataDir(dir string) Option {
	return func(d *routerDeps) { d.dataDir = dir }
}

// WithRequireLocalAuth 强制本机访问工作台/插件 UI 也必须登录（0117）。
// 默认 false：回环直连且无转发头时，/v1/workbench/me 与 /ui/<name>/session
// 可自动建立原有受保护会话；写请求的 Origin + CSRF 保护不变。
func WithRequireLocalAuth(require bool) Option {
	return func(d *routerDeps) { d.requireLocalAuth = require }
}

// WithStore 注入完整的安装存储（列表 + 安装 + 卸载）。
func WithStore(store PluginStore) Option {
	return func(d *routerDeps) {
		d.store = store
		if store != nil {
			d.plugins = store.List
		}
	}
}

// pluginEntry 是 /v1/plugins 的单个条目（016 起含工具名/简述与运行状态）。
// 复用 plugincatalog 发现模型，保证 HTTP / MCP / CLI 的字段与选择语义一致；不返回完整工具 schema
// （完整 inputSchema/outputSchema 在 GET /v1/plugins/describe 或 /{id}/describe）。
type pluginEntry = plugincatalog.PluginSummary

// NewRouter 构造框架对外的 HTTP 路由。
//
// 这里只做「注册」：把路径映射到 handler，不包含任何业务判断。
// 返回 http.Handler 而不是具体类型，是为了让调用方（app）不依赖实现细节，
// 将来换实现也不用改上层。
func NewRouter(version string, opts ...Option) http.Handler {
	deps := routerDeps{version: version}
	for _, opt := range opts {
		opt(&deps)
	}

	mux := http.NewServeMux()
	var wb *workbenchManager
	if deps.workbench != nil {
		wb = newWorkbench(*deps.workbench, deps.capability.Token)
		wb.register(mux, deps, deps.capability)
	}

	// 0099：工作台替代演示页；旧 /demo/ 保留重定向。
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/workbench/", http.StatusFound)
	})
	mux.HandleFunc("GET /demo", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/workbench/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /demo/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/workbench/", http.StatusMovedPermanently)
	})

	// 健康检查：给托盘、外部探活和运维用。
	// 不挂 /v1 前缀，因为它描述的是进程本身，不是业务资源。
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"version": version,
			"pid":     os.Getpid(),
		})
	})

	// 已安装插件列表。没有注入来源时返回空数组，而不是 nil——
	// nil 会序列化成 null，调用方还要额外判空。
	mux.HandleFunc("GET /v1/plugins", func(w http.ResponseWriter, r *http.Request) {
		entries := []pluginEntry{}
		if deps.plugins != nil {
			entries = plugincatalog.PluginCatalogSummaries(deps.plugins(), pluginRuntimeStatusMap(deps.status))
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugins": entries})
	})

	// 安装前校验：把一批清单交给 TrussGate，拿回结构化诊断。
	// 安装流程（ROADMAP M4）会复用同一套规则，保证「接口里查到的」与
	// 「安装时真正执行的」是同一份逻辑。
	mux.HandleFunc("POST /v1/check", requireAdmin(handleCheck, deps.capability))

	// 运行状态：安装成功不代表插件起来了（CR-071）。
	mux.HandleFunc("GET /v1/plugins/status", handlePluginStatus(deps.status))

	// 构建：演示页把源码目录交给自身的 `truss build`（需要令牌）。
	mux.HandleFunc("POST /v1/build", handleBuild(deps.store, deps.capability.Token, deps.capability.Insecure, deps.dataDir))

	// 插件清单原文：演示页点开详情用。
	mux.HandleFunc("GET /v1/plugins/{id}/manifest", handlePluginManifest(deps.store))
	// 016：插件发现。列表 /v1/plugins 已含工具名/简述与状态；describe 返回完整 inputSchema/outputSchema。
	mux.HandleFunc("GET /v1/plugins/describe", handlePluginDescribe(deps.plugins, deps.status, true))
	mux.HandleFunc("GET /v1/plugins/{id}/describe", handlePluginDescribe(deps.plugins, deps.status, false))

	// 最近事件：演示页用它展示能力调用审计。
	mux.HandleFunc("GET /v1/logs", handleLogs(deps.logs))

	// 安装一个插件包（zip）。body 直接是 zip 字节，不再套一层 JSON/base64：
	// 少一层编码就少一次内存拷贝和一次出错机会。
	mux.HandleFunc("POST /v1/plugins/install", handleInstall(deps.store, deps.capability.Token, deps.capability.Insecure))

	// 卸载。用路径参数而不是 query，语义更直观。
	mux.HandleFunc("DELETE /v1/plugins/{id}", handleUninstall(deps.store, deps.capability.Token, deps.capability.Insecure))

	// 按需打开一个插件（启动它的硬依赖闭包）。
	mux.HandleFunc("POST /v1/plugins/{id}/open", handleOpenPlugin(deps.open, deps.capability.Token, deps.capability.Insecure))

	// 关闭插件（含依赖它的 running 插件）。
	mux.HandleFunc("POST /v1/plugins/{id}/close", handleClosePlugin(deps.close, deps.capability.Token, deps.capability.Insecure))

	// 执行项目工作流（M21 宿主入口）。
	mux.HandleFunc("POST /v1/project/run", handleProjectRun(deps.runProject, deps.capability.Token, deps.capability.Insecure, deps.capability.AuthorizeProjectRun))
	mux.HandleFunc("POST /v1/project/run/async", handleProjectRunAsync(deps.runProjectAsync, deps.capability.Token, deps.capability.Insecure, deps.capability.AuthorizeProjectRun))
	mux.HandleFunc("POST /v1/plugins/call", handleStandalonePluginCall(deps.standaloneCall, deps.capability.Token, deps.capability.Insecure))
	if deps.pluginUI != nil {
		newPluginUI(*deps.pluginUI).register(mux, deps, deps.capability)
	}
	mux.HandleFunc("POST /v1/project/round/{action}", handleProjectRound(deps.roundAction, deps.capability))
	mux.HandleFunc("POST /v1/project/goal/{action}", handleProjectRound(deps.goalAction, deps.capability))

	// TWC planner 入口（M22 后续；provider 可显式传入或按 project/workspace/env 解析；apply=true 可写回项目）。
	mux.HandleFunc("POST /v1/twc/plan", handleTWCPlan(deps.planTWC, deps.capability.Token, deps.capability.Insecure, deps.capability.AuthorizeProjectRun))

	// 运行历史 / 状态。
	mux.HandleFunc("GET /v1/runs", handleRunList(deps.listRuns, deps.capability))
	mux.HandleFunc("GET /v1/runs/{id}", handleRunGet(deps.getRun, deps.capability))
	mux.HandleFunc("POST /v1/runs/{id}/answer", handleRunAnswer(deps.answerRun, deps.capability.Token, deps.capability.Insecure, deps.capability.AuthorizeRunProject))
	mux.HandleFunc("POST /v1/runs/{id}/cancel", handleRunCancel(deps.cancelRun, deps.capability.Token, deps.capability.Insecure, deps.capability.AuthorizeRunProject))

	// M32: 插件运行时权限申请（插件令牌）与 admin 审批端点。
	mux.HandleFunc("POST /v1/permissions/request", handlePermissionRequest(deps.capability))
	mux.HandleFunc("GET /v1/approvals", handleApprovalList(deps.capability))
	mux.HandleFunc("GET /v1/approvals/{id}", handleApprovalGet(deps.capability))
	mux.HandleFunc("POST /v1/approvals/{id}/decision", handleApprovalDecision(deps.capability))

	// 能力调用：SDK 开发的插件的文件操作都从这里过，宿主负责鉴权与记录。
	mux.HandleFunc("POST /v1/capability", handleCapability(deps.capability))

	// 插件→插件的工具调用（宿主代理，M22；plugin.call 能力 + 依赖边 + 深度上限）。
	mux.HandleFunc("POST /v1/plugin/call", handlePluginCall(deps.capability))

	// SDK 事件总线（M22）：publish/subscribe 都要求对应能力。
	mux.HandleFunc("POST /v1/bus/publish", handleBusPublish(deps.capability))
	mux.HandleFunc("POST /v1/bus/subscribe", handleBusSubscribe(deps.capability))

	// 带预算的修复：在校验的基础上生成修复计划并返回修好的清单。
	mux.HandleFunc("POST /v1/repair", requireAdmin(handleRepair, deps.capability))
	mux.HandleFunc("POST /v1/admin/stop", handleAdminStop(deps.stop, deps.capability.Token, deps.capability.Insecure))
	mux.HandleFunc("POST /v1/admin/projects/ensure", handleAdminProjectEnsure(deps.capability.EnsureProjectToken, deps.capability.Token, deps.capability.Insecure))
	// 018：项目注册管理。GET 列表（含运行态）与按 id 注销（只删注册文件）；仅 admin token。
	mux.HandleFunc("GET /v1/admin/projects", handleAdminProjectList(deps.capability.ListProjects, deps.capability.Token, deps.capability.Insecure))
	mux.HandleFunc("DELETE /v1/admin/projects/{id}", handleAdminProjectRemove(deps.capability.UnregisterProject, deps.capability.Token, deps.capability.Insecure))

	// panic 统一只由最外层 withLogging 处理（它既回 500 又写 crash 现场）；这里不再包 recover（CR-073）。
	// 只读 GET /v1/*（插件列表/状态/清单、日志、runs）统一要求管理员令牌（CR-182）。
	if wb != nil {
		return wb.withAuth(requireAdminV1GET(mux, deps.capability), deps.capability)
	}
	return requireAdminV1GET(mux, deps.capability)
}

func requireAdminV1GET(next http.Handler, deps CapabilityDeps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.HasPrefix(r.URL.Path, "/v1/") {
			// 0099 workbench: /me returns 401 itself; /snapshot checks cookie/admin itself.
			if strings.HasPrefix(r.URL.Path, "/v1/workbench/") {
				next.ServeHTTP(w, r)
				return
			}
			projectScope := strings.HasPrefix(r.URL.Path, "/v1/approvals") || strings.HasPrefix(r.URL.Path, "/v1/runs")
			if projectScope {
				// 0082 token 方案 B：项目端点只认 project token，admin 不再借 X-Truss-Project 进入。
				if !wbIsAuth(r) && deps.ProjectTokenDir == nil {
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
					return
				}
				if !wbIsAuth(r) {
					if _, ok := deps.ProjectTokenDir(r.Header.Get("X-Truss-Token")); !ok {
						writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效（项目端点需要 project token）"})
						return
					}
				}
			} else if !authorized(r, deps.Token, deps.Insecure) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// writeJSON 是唯一的响应出口。
//
// 统一出口的好处：Content-Type、HTML 转义策略、编码错误处理只在一处定义，
// 不会出现「这个接口转义了、那个没转义」的不一致。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	enc := json.NewEncoder(w)

	// 关掉 HTML 转义：默认会把 > < & 编码成 \u003e 之类。
	// 我们的响应里会出现 ">=2.0.0" 这样的版本范围，转义后人类完全没法读。
	// 这是 JSON API 而不是嵌入 HTML 的场景，关掉是安全的。
	enc.SetEscapeHTML(false)

	if err := enc.Encode(v); err != nil {
		// 此时响应头已经发出，无法再改状态码，只能记录日志。
		slog.Error("httpapi: 编码响应失败", "err", err)
	}
}

// requireAdmin 给 CPU 密集的 /v1/check /v1/repair 加管理员鉴权（本机任意进程不能白用修复器）。
func requireAdmin(next http.HandlerFunc, deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, deps.Token, deps.Insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		next(w, r)
	}
}
