// 本文件（stack.go）：运行时栈的装配与重建。
//
// 技术路线：安装/卸载/重载后整体重建（清单、策略、令牌、调度器），
// 避免各组件各持一份过期状态。
//
// truss: v2.3.0-alpha

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/platform/scheduler"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/support/bus"
	"github.com/TimeOoout/truss/twc/project"
)

// stack 持有所有"随安装/卸载变化"的状态。
type stack struct {
	// reloadMu 串行化重建：两个并发安装不能同时停旧栈、换新栈（CR-071）。
	reloadMu sync.Mutex

	// M34：多项目共享宿主。runMu 在并发阶段（M35）移除；目前保证同一时刻最多一个活动 run。
	runMu sync.Mutex
	// dataDir 是全局宿主数据目录（项目 token 写在 dataDir/projects/<id>/）。
	dataDir string
	// projects 是 Host 项目上下文/token 注册表（内建自身锁）。
	projects *host.ProjectRegistry[*stack]
	// activeProjectDir 是最近一次加载到 stack 的项目 truss.project 规范化路径（测试/串行切换用）。
	activeProjectDir string
	// ownContext 非 nil 表示这是项目级 runtime stack（M35），已固定项目上下文，不再走主栈切换。
	ownContext *projectContext
	// runsDir 是新所有权模型下项目 runs/workflows 的持久目录（<dataDir>/projects/<id>/runs/workflows）。
	runsDir string
	// runtimeGen is the generation this runtime stack was built for (project runtimes only).
	runtimeGen uint64
	uiMu       sync.Mutex
	uiActive   map[string]int
	uiStarting map[string]bool

	reg         *registry.Registry
	hostAddr    string
	logf        func(event string, fields map[string]any)
	pluginState *host.PluginRuntimeState

	// root 指向宿主主 stack（fork/runtime 的 run 在 root 汇总活动 run id，供 runs 缓存 preserve）。
	root     *stack
	runState *host.RunState
	// runCancels 是 host-wide runID → context.CancelFunc（root 持有；fork 通过 rootStack 共享）。
	runCancels sync.Map

	// idleTimeout 传给 scheduler 的空闲回收阈值（0 关闭）。
	idleTimeout time.Duration

	// newRuntime 可注入的运行时工厂：测试用它替换真实子进程（集成测试需要）。
	newRuntime func(*manifest.Manifest) (runtime.Runtime, error)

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

// effectiveAllowlist：运行时只使用项目 permissions；workspace 已按 0082 解绑（CR-360）。
func effectiveAllowlist(proj *project.ProjectSpec) []string {
	return host.EffectiveAllowlist(proj)
}

func newStack(reg *registry.Registry, hostAddr string,
	logf func(string, map[string]any)) *stack {
	return &stack{
		reg:         reg,
		hostAddr:    hostAddr,
		logf:        logf,
		pluginState: host.NewPluginRuntimeState(),
		projects:    host.NewProjectRegistry[*stack](),
		runState:    host.NewRunState(),
		events:      bus.New(),
	}
}

func (s *stack) hostNow() *capability.Host {
	return s.pluginState.Host()
}

func (s *stack) pluginsNow() map[string]string {
	out := s.pluginState.CTL()
	s.projectReg().Lock()
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc.Runtime == nil || (pc.Runtime.runtimeGen != pc.RuntimeGen && !pc.Runtime.hasActiveRuns()) {
			continue
		}
		for k, v := range pc.Runtime.pluginState.CTL() {
			out[k] = v
		}
	}
	s.projectReg().Unlock()
	return out
}

func (s *stack) hasActiveRuns() bool {
	return s.runState.HasActiveRuns()
}

func (s *stack) schedNow() *scheduler.Scheduler {
	return s.pluginState.Scheduler()
}

func (s *stack) schedulersNow() []*scheduler.Scheduler {
	var out []*scheduler.Scheduler
	if sched := s.schedNow(); sched != nil {
		out = append(out, sched)
	}
	for _, rt := range s.runtimeStacks() {
		if rs := rt.schedNow(); rs != nil {
			out = append(out, rs)
		}
	}
	return out
}

// statuses 暴露运行状态，供 /v1/plugins/status 与安装响应使用（CR-071）。
func (s *stack) statuses() []scheduler.Status {
	var sets [][]scheduler.Status
	if sched := s.schedNow(); sched != nil {
		sets = append(sets, sched.Status())
	}
	s.projectReg().Lock()
	var runtimes []*stack
	for _, pc := range s.projectReg().ProjectsLocked() {
		if pc.Runtime != nil {
			runtimes = append(runtimes, pc.Runtime)
		}
	}
	s.projectReg().Unlock()
	sort.Slice(runtimes, func(i, j int) bool { return runtimes[i].projectRootDir() < runtimes[j].projectRootDir() })
	for _, rt := range runtimes {
		if rs := rt.schedNow(); rs != nil {
			sets = append(sets, rs.Status())
		}
	}
	return host.MergePluginStatuses(sets)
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
	instanceID := "standalone"
	if s.ownContext != nil {
		instanceID = s.ownContext.ID
	}
	for name, base := range dirs {
		dir := filepath.Join(base, "instances", "standalone")
		if s.ownContext != nil {
			dir = filepath.Join(base, "instances", "projects", instanceID)
		}
		dirs[name] = dir
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建插件实例数据目录失败: %w", err)
		}
	}
	if s.events == nil {
		s.events = bus.New()
	}
	present := make(map[string]bool, len(manifests))
	for _, m := range manifests {
		present[m.Declared.Name] = true
	}
	s.events.Retain(present) // CR-safe: 卸载插件后清掉它的订阅

	// 令牌在 load 时一次生成，factory 只读；重开实例不会写已发布的 map（P-01）。
	tokenSet, err := host.NewPluginTokens(manifests)
	if err != nil {
		return err
	}
	tokens := tokenSet.Tokens
	ctl := tokenSet.CTL

	factory := host.NewPluginRuntimeFactory(s.pluginFactoryDeps(tokens, dirs, pluginDirs), dirs, pluginDirs)

	sched, err := host.NewPluginScheduler(manifests, factory, s.idleTimeout)
	if err != nil {
		return fmt.Errorf("构造调度器失败: %w", err)
	}

	capHost := host.NewCapabilityHost(manifests, s.projectSpec(), s.approvalManager(), dirs, s.projectRootDir())

	// 新栈构建成功，先原子替换指针（避免窗口内 open/close 拿到已停止的旧调度器），再停旧栈。
	s.pluginState.ReplaceAndStop(ctx, sched, capHost, tokens, ctl)
	// CR-101：新 Host 没有运行期根状态，重放 activeRuns，避免安装/卸载丢掉活动 run 的 project:/run:。
	s.runState.ApplyHostRoots(s.hostNow(), s.projectRootDir())
	return nil
}

// pluginFactoryDeps 捕捉当前 stack 的端口。capDeps 两处不能取方法值（CR-356）：
// 首次 load 发生在 app.Run 装配 capDeps 之前时，方法值会捕获零值副本。
func (s *stack) pluginFactoryDeps(tokens map[string]string, dirs, pluginDirs map[string]string) host.PluginFactoryDeps {
	return host.PluginFactoryDeps{
		Tokens:               tokens,
		InstanceID:           s.instanceID(),
		ProjectSpec:          s.projectSpec(),
		HostAddr:             s.hostAddr,
		ProjectRoot:          s.projectRootDir(),
		Logf:                 s.logf,
		NewRuntime:           s.newRuntime,
		PythonInterpreter:    s.pythonInterpreter,
		PreparePythonRuntime: s.preparePythonRuntime,
		OpenFileForPlugin: func(plugin, path, mode string) (*capability.OpenedFile, error) {
			return s.capDeps.OpenFileForPlugin(plugin, path, mode)
		},
		HostNow:      s.hostNow,
		CallPlugin:   s.callPlugin,
		BusSubscribe: s.busSubscribe,
		BusPublish:   s.busPublish,
		ExecForPlugin: func(plugin, capName string, args map[string]string) (any, error) {
			return s.capDeps.ExecForPlugin(plugin, capName, args)
		},
	}
}

func (s *stack) instanceID() string {
	if s.ownContext != nil {
		return s.ownContext.ID
	}
	return "standalone"
}

// startErr 启动当前调度器并返回失败原因
func (s *stack) startErr(ctx context.Context) error {
	return s.pluginState.Start(ctx)
}

// reload 是安装/卸载之后的完整重建：load + 重新打开此前处于 running 的插件。
// v2 按需启动：新安装的插件不会自动启动，等用户 Open 或项目 workflow 调用（M21）。
func (s *stack) reload(ctx context.Context) error {
	wasRunning := host.RunningPluginIDs(s.schedNow())
	if err := s.load(ctx); err != nil {
		return err
	}
	// M35：主栈插件清单变化后，已缓存的项目 runtime 也要重建（撤销旧 tokens/加载新清单）。
	if s.ownContext == nil {
		if err := s.refreshProjectRuntimes(ctx); err != nil {
			return err
		}
	}
	host.ReopenRunningPlugins(ctx, s.schedNow(), wasRunning, s.logf)
	return nil
}

// close 关闭一个插件（连同依赖它的 running 插件）。
func (s *stack) close(ctx context.Context, recordID string) error {
	name, version, err := host.FindInstalledPlugin(s.reg, recordID)
	if err != nil {
		return err
	}
	nodeID := manifest.NodeID(name, version)
	return host.CloseOnSchedulers(ctx, s.schedulersNow(), nodeID)
}

// reapIdle 回收空闲插件并返回被停止的实例 ID。
func (s *stack) reapIdle(ctx context.Context) []string {
	return host.ReapIdleSchedulers(ctx, s.schedulersNow())
}

// open 按需打开一个已安装插件（recordID 是安装记录 id），启动其硬依赖闭包。
func (s *stack) open(ctx context.Context, recordID string) error {
	return host.OpenInstalledPlugin(ctx, s.pluginState, s.reg, recordID)
}

// stopAll 停掉当前所有实例：升级会删旧产物目录，进程占着文件就删不掉。
func (s *stack) stopAll(ctx context.Context) {
	// CR-286：先把项目 runtime 全部失效并递增 generation，再停 scheduler，避免窗口内新 run 拿到已停实例。
	s.invalidateProjectRuntimes()
	host.StopAllSchedulers(ctx, s.schedulersNow())
}

func (s *stack) stopInstalledRecord(recordID string) {
	if s == nil {
		return
	}
	// CR-286：卸载/升级失败时旧 runtime/token 也不能继续被视为 fresh。
	s.invalidateProjectRuntimes()
	host.StopInstalledPlugin(context.Background(), s.reg, s.schedulersNow(), recordID)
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
