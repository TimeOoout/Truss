// 本文件（stack.go）：运行时栈的装配与重建。
//
// 技术路线：安装/卸载/重载后整体重建（清单、策略、令牌、调度器），
// 避免各组件各持一份过期状态。
//
// truss: v2.3.0-alpha

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/bus"
	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/pluginconfig"
	"github.com/TimeOoout/truss/internal/pythonenv"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/internal/scheduler"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

// stack 持有所有"随安装/卸载变化"的状态。
type stack struct {
	mu sync.RWMutex

	// reloadMu 串行化重建：两个并发安装不能同时停旧栈、换新栈（CR-071）。
	reloadMu sync.Mutex

	// M34：多项目共享宿主。runMu 在并发阶段（M35）移除；目前保证同一时刻最多一个活动 run。
	runMu sync.Mutex
	// dataDir 是全局宿主数据目录（项目 token 写在 dataDir/projects/<id>/）。
	dataDir string
	// projectsMu 保护 projects / projectTokens。
	projectsMu    sync.Mutex
	projects      map[string]*projectContext
	projectTokens map[string]string
	// activeProjectDir 是最近一次加载到 stack 的项目 truss.project 规范化路径（测试/串行切换用）。
	activeProjectDir string
	// ownContext 非 nil 表示这是项目级 runtime stack（M35），已固定项目上下文，不再走主栈切换。
	ownContext *projectContext
	// runsDir 是新所有权模型下项目 runs/workflows 的持久目录（<dataDir>/projects/<id>/runs/workflows）。
	runsDir string
	// runtimeGen is the generation this runtime stack was built for (project runtimes only).
	runtimeGen uint64

	reg      *registry.Registry
	hostAddr string
	logf     func(event string, fields map[string]any)

	// runStateMu 保护 activeRuns。单个活动 run 时 project:/run: 指向它；
	// 并发多个 run 时两者 fail closed（空），避免跨 run 串写。
	runStateMu sync.Mutex
	activeRuns map[string]runScope
	// root 指向宿主主 stack（fork/runtime 的 run 在 root 汇总活动 run id，供 runs 缓存 preserve）。
	root           *stack
	activeIDsMu    sync.Mutex
	activeRunIDs   map[string]bool
	activeProjects map[string]int

	// idleTimeout 传给 scheduler 的空闲回收阈值（0 关闭）。
	idleTimeout time.Duration

	// newRuntime 可注入的运行时工厂：测试用它替换真实子进程（集成测试需要）。
	newRuntime func(*manifest.Manifest) (runtime.Runtime, error)

	sched  *scheduler.Scheduler
	host   *capability.Host
	ctl    map[string]string
	tokens map[string]string

	// events 是插件事件总线（topic → 订阅插件名）；subscription 生命周期跟进程一致，load 时 prune 已卸载插件。
	events *bus.Broker

	// toolchainRoot 是托管工具链根（<data>/.toolchain 或 TRUSS_TOOLCHAIN_DIR）；python 自动下载用。
	toolchainRoot string

	// capDeps 是能力网关的依赖集合；wasm stdio 桥复用 ExecForPlugin。
	capDeps httpapi.CapabilityDeps
}

func (s *stack) projectRootDir() string {
	if s.ownContext != nil {
		return s.ownContext.Root
	}
	return ""
}

func (s *stack) approvalManager() *capability.ApprovalManager {
	if s.ownContext != nil {
		return s.ownContext.Approvals
	}
	return nil
}

func (s *stack) projectSpec() *project.ProjectSpec {
	if s.ownContext != nil {
		return s.ownContext.Spec
	}
	return nil
}

// runScope 是一个活动工作流运行的目录作用域。
type runScope struct {
	projectRoot string
	runDir      string
}

// effectiveAllowlist：项目 permissions 优先，否则工作区 permissions；都为空则无白名单限制。
func effectiveAllowlist(ws *workspace.Workspace, proj *project.ProjectSpec) []string {
	// 用 nil vs 非 nil 空切片区分“未写 permissions”与“显式写 [] = 全拒绝”。
	if proj != nil && proj.Permissions != nil {
		return proj.Permissions
	}
	if ws != nil && ws.Permissions != nil {
		return ws.Permissions
	}
	return nil
}

func newStack(reg *registry.Registry, hostAddr string,
	logf func(string, map[string]any)) *stack {
	return &stack{
		reg:      reg,
		hostAddr: hostAddr,
		logf:     logf,
		ctl:      map[string]string{},
		tokens:   map[string]string{},
		events:   bus.New(),
	}
}

func (s *stack) hostNow() *capability.Host {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.host
}

func (s *stack) pluginsNow() map[string]string {
	out := map[string]string{}
	s.mu.RLock()
	for k, v := range s.ctl {
		out[k] = v
	}
	s.mu.RUnlock()
	s.projectsMu.Lock()
	for _, pc := range s.projects {
		if pc.Runtime == nil || (pc.Runtime.runtimeGen != pc.RuntimeGen && !pc.Runtime.hasActiveRuns()) {
			continue
		}
		pc.Runtime.mu.RLock()
		for k, v := range pc.Runtime.ctl {
			out[k] = v
		}
		pc.Runtime.mu.RUnlock()
	}
	s.projectsMu.Unlock()
	return out
}

func (s *stack) hasActiveRuns() bool {
	s.runStateMu.Lock()
	defer s.runStateMu.Unlock()
	return len(s.activeRuns) > 0
}

func (s *stack) schedNow() *scheduler.Scheduler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sched
}

// statuses 暴露运行状态，供 /v1/plugins/status 与安装响应使用（CR-071）。
func (s *stack) statuses() []scheduler.Status {
	s.mu.RLock()
	sched := s.sched
	s.mu.RUnlock()
	var out []scheduler.Status
	index := map[string]int{}
	addStatus := func(items []scheduler.Status) {
		for _, st := range items {
			if i, ok := index[st.ID]; ok {
				// 同插件多实例状态确定性合并：任一 running 则 running；否则 later（sorted runtime）覆盖。
				if out[i].State != scheduler.StateRunning || st.State == scheduler.StateRunning {
					out[i] = st
				}
			} else {
				index[st.ID] = len(out)
				out = append(out, st)
			}
		}
	}
	if sched != nil {
		addStatus(sched.Status())
	}
	s.projectsMu.Lock()
	var runtimes []*stack
	for _, pc := range s.projects {
		if pc.Runtime != nil {
			runtimes = append(runtimes, pc.Runtime)
		}
	}
	s.projectsMu.Unlock()
	sort.Slice(runtimes, func(i, j int) bool { return runtimes[i].projectRootDir() < runtimes[j].projectRootDir() })
	for _, rt := range runtimes {
		rt.mu.RLock()
		rs := rt.sched
		rt.mu.RUnlock()
		if rs != nil {
			addStatus(rs.Status())
		}
	}
	return out
}

// load 按注册表重建整套运行时状态（不启动）。
//
// 先构建、后替换：构建失败时旧调度器原样运行，不会被"停掉一半"（CR-071）。
func (s *stack) load(ctx context.Context) error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	manifests, dirs, pluginDirs, err := host.LoadInstalled(s.reg)
	if err != nil {
		return fmt.Errorf("读取已安装插件失败: %w", err)
	}
	if s.events == nil {
		s.events = bus.New()
	}
	present := make(map[string]bool, len(manifests))
	for _, m := range manifests {
		present[m.Declared.Name] = true
	}
	s.events.Retain(present) // CR-safe: 卸载插件后清掉它的订阅

	tokens := make(map[string]string, len(manifests))
	ctl := make(map[string]string, len(manifests))
	// 令牌在 load 时一次生成，factory 只读；重开实例不会写已发布的 map（P-01）。
	for _, m := range manifests {
		if _, exists := tokens[m.Declared.Name]; exists {
			continue
		}
		pt, err := host.NewToken()
		if err != nil {
			return fmt.Errorf("生成插件令牌失败: %w", err)
		}
		tokens[m.Declared.Name] = pt
		ctl[pt] = m.Declared.Name
	}

	factory := func(m *manifest.Manifest) (runtime.Runtime, error) {
		name := m.Declared.Name
		pt, ok := tokens[name]
		if !ok {
			return nil, fmt.Errorf("插件 %s 缺少已分配令牌", name)
		}

		// M23：合并插件默认 → 工作区 pluginDefaults → 项目 plugins.<id>.config，
		// 通过 TRUSS_PLUGIN_CONFIG 交给插件（sdk.Config() 读取）。
		cfg, cfgErr := pluginconfig.Resolve(m, nil, s.projectSpec())
		if cfgErr != nil {
			return nil, cfgErr
		}

		if s.newRuntime != nil {
			return s.newRuntime(m)
		}

		opts := []runtime.ExecOption{
			runtime.WithWorkDir(pluginDirs[name], dirs[name]),
			runtime.WithToken(pt),
			// CI/冷缓存下 go build 类插件工具可能超过 30s；给工具调用 2 分钟预算。
			runtime.WithTimeouts(0, 0, 2*time.Minute),
			runtime.WithEnv(
				"TRUSS_HOST_ADDR="+s.hostAddr,
				"TRUSS_HOST_TOKEN="+pt,
				"TRUSS_PLUGIN_CONFIG="+string(cfg),
				"TRUSS_PROJECT_ROOT="+s.projectRootDir(),
			),
		}
		if m.Declared.Mode == manifest.ModePython {
			// CR-127：解释器解析（含自动下载）与 venv/pip 准备都移到 Open/Start（请求 ctx，最长 10 分钟）；
			// load 的 factory 只构造懒运行时，不做网络/磁盘重活。
			pyOpts := append([]runtime.ExecOption{}, opts...)
			return pythonenv.NewLazyRuntime(name, func(ctx context.Context) (runtime.Runtime, error) {
				py, perr := s.pythonInterpreter(ctx)
				if perr != nil {
					return nil, perr
				}
				prepared, err := s.preparePythonRuntime(ctx, name, m, py)
				if err != nil {
					return nil, err
				}
				return runtime.NewPythonFromManifestWithInterpreter(m, prepared, pyOpts...)
			}), nil
		}
		if m.Declared.Mode == manifest.ModeWasm {
			return runtime.NewWasmFromManifest(m, runtime.WasmConfig{
				WorkDir: pluginDirs[name],
				Env: []string{
					"TRUSS_PLUGIN_CONFIG=" + string(cfg),
					"TRUSS_PLUGIN_NAME=" + m.Declared.Name,
					"TRUSS_PLUGIN_VERSION=" + m.Declared.Version,
					"TRUSS_PLUGIN_DATA=" + dirs[name],
					"TRUSS_PROJECT_ROOT=" + s.projectRootDir(),
				},
				OpenFile: func(_ context.Context, path, mode string) (runtime.WasmFile, error) {
					f, err := s.capDeps.OpenFileForPlugin(name, path, mode)
					if err != nil {
						return nil, err
					}
					return f, nil
				},
				Audit: s.logf,
				Capability: func(ctx context.Context, capName string, args map[string]string) (any, error) {
					switch capName {
					case "permission.request":
						h := s.hostNow()
						if h == nil {
							return nil, fmt.Errorf("能力网关未就绪")
						}
						ap, err := h.RequestApproval(name, args["capability"], args["reason"])
						if err != nil {
							return nil, err
						}
						return ap, nil
					case "plugin.call":
						input := json.RawMessage(strings.TrimSpace(args["input"]))
						if len(input) == 0 {
							input = json.RawMessage("null")
						}
						depth := runtime.CallDepth(ctx) + 1
						if depth < 1 {
							depth = 1
						}
						data, err := s.callPlugin(ctx, name, args["target"], args["tool"], depth, input)
						if err != nil {
							if s.logf != nil {
								s.logf("plugin.call.denied", map[string]any{"caller": name, "target": args["target"], "tool": args["tool"], "error": err.Error(), "via": "wasm"})
							}
							return nil, err
						}
						if s.logf != nil {
							s.logf("plugin.call", map[string]any{"caller": name, "target": args["target"], "tool": args["tool"], "depth": depth, "via": "wasm"})
						}
						return json.RawMessage(data), nil
					case "bus.subscribe":
						err := s.busSubscribe(ctx, name, args["topic"])
						if s.logf != nil {
							if err != nil {
								s.logf("bus.subscribe.denied", map[string]any{"caller": name, "topic": args["topic"], "error": err.Error(), "via": "wasm"})
							} else {
								s.logf("bus.subscribe", map[string]any{"caller": name, "topic": args["topic"], "via": "wasm"})
							}
						}
						return nil, err
					case "bus.publish":
						data := args["data"]
						if strings.TrimSpace(data) == "" {
							data = "null"
						}
						err := s.busPublish(ctx, name, args["topic"], json.RawMessage(data))
						if s.logf != nil {
							if err != nil {
								s.logf("bus.publish.denied", map[string]any{"caller": name, "topic": args["topic"], "error": err.Error(), "via": "wasm"})
							} else {
								s.logf("bus.publish", map[string]any{"caller": name, "topic": args["topic"], "via": "wasm"})
							}
						}
						return nil, err
					}
					return s.capDeps.ExecForPlugin(name, capName, args)
				},
			})
		}
		return runtime.NewExecFromManifest(m, opts...)
	}

	sched, err := scheduler.New(manifests, factory, scheduler.WithContinueOnError(), scheduler.WithDeferredDependencyCheck(),
		scheduler.WithIdleTimeout(s.idleTimeout))
	if err != nil {
		return fmt.Errorf("构造调度器失败: %w", err)
	}

	dataRoot := func(plugin string) (string, error) {
		d, ok := dirs[plugin]
		if !ok {
			return "", fmt.Errorf("未知插件 %q", plugin)
		}
		return d, nil
	}
	host := capability.NewHost(capability.NewPolicy(manifests,
		capability.WithAllowlist(effectiveAllowlist(nil, s.projectSpec())),
		capability.WithApprovals(s.approvalManager())), dataRoot,
		capability.WithWorkspaceRoot(""),
		capability.WithProjectRoot(s.projectRootDir()))

	// 新栈构建成功，先原子替换指针（避免窗口内 open/close 拿到已停止的旧调度器），再停旧栈。
	s.mu.Lock()
	old := s.sched
	s.sched = sched
	s.host = host
	s.tokens = tokens
	s.ctl = ctl
	s.mu.Unlock()
	if old != nil {
		_ = old.Stop(context.WithoutCancel(ctx))
	}
	// CR-101：新 Host 没有运行期根状态，重放 activeRuns，避免安装/卸载丢掉活动 run 的 project:/run:。
	s.runStateMu.Lock()
	if h := s.hostNow(); h != nil {
		s.applyRunRootsLocked(h)
	}
	s.runStateMu.Unlock()
	return nil
}

// startErr 启动当前调度器并返回失败原因
func (s *stack) startErr(ctx context.Context) error {
	s.mu.RLock()
	sched := s.sched
	s.mu.RUnlock()
	if sched == nil {
		return nil
	}
	return sched.Start(ctx)
}

// reload 是安装/卸载之后的完整重建：load + 重新打开此前处于 running 的插件。
// v2 按需启动：新安装的插件不会自动启动，等用户 Open 或项目 workflow 调用（M21）。
func (s *stack) reload(ctx context.Context) error {
	wasRunning := []string{}
	if old := s.schedNow(); old != nil {
		for _, st := range old.Status() {
			if st.State == scheduler.StateRunning {
				wasRunning = append(wasRunning, st.ID)
			}
		}
	}
	if err := s.load(ctx); err != nil {
		return err
	}
	// M35：主栈插件清单变化后，已缓存的项目 runtime 也要重建（撤销旧 tokens/加载新清单）。
	if s.ownContext == nil {
		if err := s.refreshProjectRuntimes(ctx); err != nil {
			return err
		}
	}
	sched := s.schedNow()
	if sched == nil {
		return nil
	}
	for _, id := range wasRunning {
		if err := sched.Open(ctx, id); err != nil && s.logf != nil {
			s.logf("plugin.reopen.failed", map[string]any{"plugin": id, "error": err.Error()})
		}
	}
	return nil
}

// close 关闭一个插件（连同依赖它的 running 插件）。
func (s *stack) close(ctx context.Context, recordID string) error {
	var name, version string
	found := false
	for _, rec := range s.reg.List() {
		if rec.ID == recordID {
			name, version = rec.Name, rec.Version
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("未找到插件记录 %s", recordID)
	}
	nodeID := manifest.NodeID(name, version)
	var errs []error
	var notFound error
	hadScheduler := false
	closed := false
	closeOne := func(sc *scheduler.Scheduler) {
		if sc == nil {
			return
		}
		hadScheduler = true
		if err := sc.Close(ctx, nodeID); err != nil {
			if errors.Is(err, scheduler.ErrStopped) || strings.Contains(err.Error(), "未找到插件") {
				notFound = err
			} else {
				errs = append(errs, err)
			}
		} else {
			closed = true
		}
	}
	closeOne(s.schedNow())
	for _, rt := range s.runtimeStacks() {
		if rt == s {
			continue
		}
		if rs := rt.schedNow(); rs != nil {
			closeOne(rs)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if !closed && !hadScheduler {
		return fmt.Errorf("调度器未就绪")
	}
	if !closed && notFound != nil {
		return notFound
	}
	return nil
}

// reapIdle 回收空闲插件并返回被停止的实例 ID。
func (s *stack) reapIdle(ctx context.Context) []string {
	var out []string
	seen := map[string]bool{}
	schedulers := []*scheduler.Scheduler{}
	if sched := s.schedNow(); sched != nil {
		schedulers = append(schedulers, sched)
	}
	for _, rt := range s.runtimeStacks() {
		if rs := rt.schedNow(); rs != nil {
			schedulers = append(schedulers, rs)
		}
	}
	for _, sched := range schedulers {
		for _, id := range sched.ReapIdle(ctx) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// open 按需打开一个已安装插件（recordID 是安装记录 id），启动其硬依赖闭包。
func (s *stack) open(ctx context.Context, recordID string) error {
	var name, version string
	found := false
	for _, rec := range s.reg.List() {
		if rec.ID == recordID {
			name, version = rec.Name, rec.Version
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("未找到插件记录 %s", recordID)
	}
	sched := s.schedNow()
	if sched == nil {
		return fmt.Errorf("调度器未就绪")
	}
	if h := s.hostNow(); h != nil {
		h.ResetUsage(name)
	}
	return sched.Open(ctx, manifest.NodeID(name, version))
}

// stopAll 停掉当前所有实例：升级会删旧产物目录，进程占着文件就删不掉。
func (s *stack) stopAll(ctx context.Context) {
	// CR-286：先把项目 runtime 全部失效并递增 generation，再停 scheduler，避免窗口内新 run 拿到已停实例。
	s.invalidateProjectRuntimes()
	schedulers := []*scheduler.Scheduler{}
	if sched := s.schedNow(); sched != nil {
		schedulers = append(schedulers, sched)
	}
	for _, rt := range s.runtimeStacks() {
		if rs := rt.schedNow(); rs != nil {
			schedulers = append(schedulers, rs)
		}
	}
	for _, sched := range schedulers {
		_ = sched.Stop(context.WithoutCancel(ctx))
	}
}

func (s *stack) stop(ctx context.Context) {
	s.stopAll(ctx)
}

// hostProxy 让 HTTP 层始终使用"当前"的能力宿主。
type hostProxy struct{ st *stack }

func (p hostProxy) Read(plugin, path string) ([]byte, error) {
	return p.st.hostNow().Read(plugin, path)
}

func (p hostProxy) Write(plugin, path string, data []byte) error {
	return p.st.hostNow().Write(plugin, path, data)
}

func (p hostProxy) Stat(plugin, path string) (os.FileInfo, error) {
	return p.st.hostNow().Stat(plugin, path)
}

func (p hostProxy) List(plugin, path string) ([]os.DirEntry, error) {
	return p.st.hostNow().List(plugin, path)
}

func (p hostProxy) OpenFile(plugin, path, mode string) (*capability.OpenedFile, error) {
	return p.st.hostNow().OpenFile(plugin, path, mode)
}

func (p hostProxy) RequestApproval(plugin, capabilityName, reason string) (capability.Approval, error) {
	h := p.st.hostNow()
	if h == nil {
		return capability.Approval{}, fmt.Errorf("能力网关未就绪")
	}
	return h.RequestApproval(plugin, capabilityName, reason)
}
