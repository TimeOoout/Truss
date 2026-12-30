// Package scheduler 按依赖图的拓扑分层启动插件。
//
// 分层来自 internal/contract/graph 的 Kahn 算法：第 0 层是没有硬依赖的插件，
// 上一层依赖下一层。同一层内的插件互不依赖，可以并发启动。
//
// 这一层刻意只做三件事：启动、探活、停止。它不碰能力鉴权、不碰缓存——
// 那些属于 Bus/能力网关，混进来会让调度器变成第二个"什么都管"的地方。
// 本文件（scheduler.go）：按拓扑层启动/停止插件，同层并发、失败回滚。
//
// truss: v2.7.4-alpha
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/contract/gate"
	"github.com/TimeOoout/truss/internal/contract/graph"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// State 是单个插件的调度状态。
type State string

const (
	StatePending State = "pending"
	StateRunning State = "running"
	StateFailed  State = "failed"
	StateStopped State = "stopped"
)

// 调度器错误。上层据此区分「已经跑起来了」和「已经关了」。
var (
	ErrAlreadyStarted = errors.New("scheduler: 已经启动")
	ErrStopped        = errors.New("scheduler: 已经停止")
)

// Factory 为一个插件创建运行时实例。
//
// 做成函数而不是让调度器自己判断 native/external：调度器不需要知道
// 插件是 WASM 还是子进程，那是运行时的实现细节。
type Factory func(*manifest.Manifest) (runtime.Runtime, error)

// Instance 是一个插件的调度记录。
type Instance struct {
	ID       string
	Manifest *manifest.Manifest
	Runtime  runtime.Runtime

	mu          sync.Mutex
	state       State
	err         error
	layer       int
	lastUsed    time.Time
	inFlight    int
	pending     []func()
	startCancel context.CancelFunc
}

// touch 记录最近一次使用（供空闲回收）。
func (i *Instance) touch(t time.Time) {
	i.mu.Lock()
	i.lastUsed = t
	i.mu.Unlock()
}

func (i *Instance) beginCall() {
	i.mu.Lock()
	i.inFlight++
	i.mu.Unlock()
}

func (i *Instance) enqueue(fn func()) {
	i.mu.Lock()
	i.pending = append(i.pending, fn)
	i.mu.Unlock()
}

func (i *Instance) drainPending() []func() {
	i.mu.Lock()
	p := i.pending
	i.pending = nil
	i.mu.Unlock()
	return p
}

func (i *Instance) endCall() {
	i.mu.Lock()
	if i.inFlight > 0 {
		i.inFlight--
	}
	i.mu.Unlock()
}

func (i *Instance) busy() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.inFlight > 0
}

func (i *Instance) usedAt() time.Time {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.lastUsed
}

// Status 是某个插件在调度器里的当前状态。
func (i *Instance) Status() Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	out := Status{ID: i.ID, State: i.state, Layer: i.layer}
	if i.err != nil {
		out.Error = i.err.Error()
	} else if i.state == StatePending {
		out.Note = "等待首次打开（按需启动）；首次调用或 truss plugin open 时启动"
	}
	return out
}

func (i *Instance) set(state State, err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.state = state
	i.err = err
}

// Status 是对外报告的快照。
type Status struct {
	ID    string `json:"id"`
	State State  `json:"state"`
	Layer int    `json:"layer"`
	Error string `json:"error,omitempty"`
	// Note 解释状态本身（例如 pending 是按需启动、尚未被首次打开），不是错误。
	Note string `json:"note,omitempty"`
}

// Option 是可调参数。
type Option func(*Scheduler)

// WithIdleTimeout 设置空闲回收阈值（0 关闭）。
func WithIdleTimeout(d time.Duration) Option { return func(s *Scheduler) { s.idleTimeout = d } }

// WithDeferredDependencyCheck：缺硬依赖（G-002/G-003）不在构造期拒绝整个调度器，
// 而是把受影响的插件标记为 failed（Runtime=nil，不会启动），其它插件照常启动。
// 对应 M21：安装期不检查依赖闭包、激活期检查。
func WithDeferredDependencyCheck() Option {
	return func(s *Scheduler) { s.deferDepCheck = true }
}

// WithContinueOnError 让单个插件启动失败时不再中止整次启动。
//
// 本地软件里，一个插件坏了不应该让整个框架起不来——标记失败、记录日志、
// 继续启动其余插件，比"全有或全无"更符合使用预期。
func WithContinueOnError() Option {
	return func(s *Scheduler) { s.continueOnErr = true }
}

// WithStartTimeout 设置单个插件的启动（含健康检查）超时。
func WithStartTimeout(d time.Duration) Option {
	return func(s *Scheduler) {
		if d > 0 {
			s.startTimeout = d
		}
	}
}

// Scheduler 管理一批插件的启停。
type Scheduler struct {
	factory      Factory
	startTimeout time.Duration

	mu        sync.Mutex
	instances map[string]*Instance
	layers    [][]string
	started   bool
	stopped   bool

	// continueOnErr 为 true 时，单个插件失败不中止整次启动。
	continueOnErr bool

	// deferDepCheck 为 true 时，缺硬依赖的插件不使 New 失败，而是标记为 failed。
	deferDepCheck bool

	// idleTimeout > 0 时，ReapIdle 会停止空闲超时的 running 实例。
	idleTimeout time.Duration

	// openMu 串行化按需打开（Open），避免两个打开操作并发启动同一插件。
	openMu   sync.Mutex
	failures []error
}

// New 校验输入并构造调度器。
//
// 构造阶段就拒绝三类输入，而不是等到 Start 才失败：
//   - 阻塞级违规（缺依赖、成环、能力越权）——跑起来也是错的；
//   - 依赖图建不起来（版本号非法等）；
//   - 有环——分层本身无解。
func New(ms []*manifest.Manifest, f Factory, opts ...Option) (*Scheduler, error) {
	if f == nil {
		return nil, errors.New("scheduler: factory 不能为空")
	}

	s := &Scheduler{
		factory:      f,
		startTimeout: 10 * time.Second,
		instances:    make(map[string]*Instance, len(ms)),
	}
	for _, opt := range opts {
		opt(s)
	}

	res, err := gate.Check(ms)
	if err != nil {
		return nil, fmt.Errorf("scheduler: 校验失败: %w", err)
	}
	if res.Blocking() {
		// 只报第一条，避免把几十条诊断塞进一个 error；完整诊断在 res.Violations。
		for _, v := range res.Violations {
			if v.Severity != manifest.SeverityError {
				continue
			}
			if s.deferDepCheck && (v.RuleID == gate.RulePhantom || v.RuleID == gate.RuleVersionMiss) {
				continue // 激活期：由下面 blockedByDeps 标为 failed
			}
			return nil, fmt.Errorf("scheduler: 存在阻塞级违规，拒绝调度: [%s] %s", v.RuleID, v.Message)
		}
	}
	blocked := map[string]string{}
	if s.deferDepCheck {
		blocked = blockedByDeps(ms)
	}

	g, err := graph.Build(ms)
	if err != nil {
		return nil, fmt.Errorf("scheduler: 构建依赖图失败: %w", err)
	}
	layers, err := g.Layers()
	if err != nil {
		return nil, fmt.Errorf("scheduler: 依赖成环，无法分层: %w", err)
	}

	s.layers = layers
	for layerIdx, layer := range layers {
		for _, id := range layer {
			m := findByNodeID(ms, id)
			if m == nil {
				return nil, fmt.Errorf("scheduler: 图层里的节点 %q 找不到对应清单", id)
			}
			if reason, bad := blocked[id]; bad {
				s.instances[id] = &Instance{ID: id, Manifest: m, state: StateFailed, err: errors.New(reason), layer: layerIdx}
				continue
			}
			rt, err := f(m)
			if err != nil {
				// 构造阶段也要尊重 continueOnErr：wasm 插件在 M10 之前
				// 创建不出运行时，不该让整个框架起不来（验收 CR-049）。
				if s.continueOnErr {
					// 关键：仍然要为它建一个"失败"实例。
					// layers 里保留了这个节点，Start 会按 ID 取实例——
					// 不建实例就会拿到 nil 并 panic（第二次验收实测）。
					s.instances[id] = &Instance{
						ID:       id,
						Manifest: m,
						state:    StateFailed,
						err:      err,
						layer:    layerIdx,
					}
					s.failures = append(s.failures,
						fmt.Errorf("为 %s 创建运行时失败: %w", id, err))
					continue
				}
				return nil, fmt.Errorf("scheduler: 为 %s 创建运行时失败: %w", id, err)
			}
			s.instances[id] = &Instance{
				ID:       id,
				Manifest: m,
				Runtime:  rt,
				state:    StatePending,
				layer:    layerIdx,
			}
		}
	}

	return s, nil
}

// Start 按层启动全部插件。
//
// 任何一层失败都会**回滚**：已经启动的插件被停掉，调度器标记为已停止。
// 不回滚会留下一半插件在跑——对用户来说比"没启动"更难解释。
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	// 先判 stopped：启动失败回滚后 started 和 stopped 都为 true，
	// 此时最准确的答复是「这个调度器已经停止」，而不是「已经启动过」。
	if s.stopped {
		s.mu.Unlock()
		return ErrStopped
	}
	if s.started {
		s.mu.Unlock()
		return ErrAlreadyStarted
	}
	s.started = true
	layers := s.layers
	s.mu.Unlock()

	for _, layer := range layers {
		// Stop 之后不要继续拉起后续层：Stop 只停已经 running 的实例，
		// 进行中的 Start 若不停手，会再起一批进程（CR-056）。
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if stopped {
			return ErrStopped
		}

		if err := s.startLayer(ctx, layer); err != nil {
			if s.continueOnErr {
				s.mu.Lock()
				s.failures = append(s.failures, err)
				s.mu.Unlock()
				continue
			}
			// 用 WithoutCancel：调用方的 ctx 可能已经超时，
			// 但清理动作不该被同一个超时打断。
			_ = s.Stop(context.WithoutCancel(ctx))
			return err
		}
	}
	s.mu.Lock()
	errs := append([]error(nil), s.failures...)
	s.mu.Unlock()
	return errors.Join(errs...)
}

// Open 按需打开一个插件：启动它和它的全部硬依赖闭包，已经运行的复用（M21）。
// 注意（CR-110）：调用期间持 openMu；被打开插件的 Startup 钩子若经 sdk.Call 触发 Open，会等待本锁直到健康检查超时。
// 返回 error 表示找不到插件、依赖闭包不满足或启动失败；失败时回滚本次新启动的实例。
func (s *Scheduler) Open(ctx context.Context, id string) error {
	s.openMu.Lock()
	defer s.openMu.Unlock()

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return ErrStopped
	}
	target, ok := s.instances[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("scheduler: 未找到插件 %s", id)
	}
	instances := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		instances = append(instances, inst)
	}
	layers := s.layers
	s.mu.Unlock()

	byName := map[string][]*Instance{}
	for _, inst := range instances {
		byName[inst.Manifest.Declared.Name] = append(byName[inst.Manifest.Declared.Name], inst)
		if pid := manifest.PluginID(inst.Manifest); pid != inst.Manifest.Declared.Name {
			byName[pid] = append(byName[pid], inst)
		}
	}
	needed := map[string]bool{}
	var visit func(inst *Instance) error
	visit = func(inst *Instance) error {
		if needed[inst.ID] {
			return nil
		}
		for _, dep := range inst.Manifest.Declared.Dependencies.Hard {
			r, err := manifest.ParseRange(dep.VersionRange)
			if err != nil {
				return fmt.Errorf("插件 %s 的依赖版本范围非法: %w", inst.ID, err)
			}
			var chosen *Instance
			var best manifest.Version
			for _, cand := range byName[dep.Name] {
				v, err := manifest.ParseVersion(cand.Manifest.Declared.Version)
				if err != nil || !r.Contains(v) {
					continue
				}
				if st := cand.Status(); st.State == StateFailed && cand.Runtime == nil {
					continue // 被激活检查阻塞的候选不可用
				}
				if chosen == nil || v.Compare(best) > 0 {
					chosen, best = cand, v
				}
			}
			if chosen == nil {
				return fmt.Errorf("插件 %s 的硬依赖 %q（%s）未安装或不可用", inst.ID, dep.Name, dep.VersionRange)
			}
			if err := visit(chosen); err != nil {
				return err
			}
		}
		needed[inst.ID] = true
		return nil
	}
	if err := visit(target); err != nil {
		return err
	}

	started := make([]*Instance, 0)
	rollback := func() {
		for i := len(started) - 1; i >= 0; i-- {
			_ = started[i].Runtime.Stop(context.WithoutCancel(ctx))
			started[i].set(StateStopped, nil)
		}
	}
	for _, layer := range layers {
		for _, lid := range layer {
			if !needed[lid] {
				continue
			}
			inst := s.instances[lid]
			if inst == nil || inst.Runtime == nil {
				rollback()
				return fmt.Errorf("插件 %s 不可启动（没有运行时）", lid)
			}
			if st := inst.Status(); st.State == StateRunning {
				inst.touch(time.Now())
				continue
			}
			if err := s.startOne(ctx, inst); err != nil {
				rollback()
				return err
			}
			started = append(started, inst)
		}
	}
	target.touch(time.Now())
	return nil
}

// schedulerMatchesPlugin matches a short name or a publisher/name identity.
func schedulerMatchesPlugin(m *manifest.Manifest, name string) bool {
	if m == nil {
		return false
	}
	name = strings.TrimSpace(name)
	return strings.EqualFold(m.Declared.Name, name) || strings.EqualFold(manifest.PluginID(m), name)
}

func schedulerDepMatches(depName, query string) bool {
	if depName == query {
		return true
	}
	return strings.HasSuffix(strings.ToLower(query), "/"+strings.ToLower(depName))
}

// AfterCallByName 在指定名字/身份插件当前调用结束（endCall 之后、返回调用方之前）执行 fn；用于自订阅事件延迟投递。
func (s *Scheduler) AfterCallByName(name string, fn func()) bool {
	s.mu.Lock()
	var target *Instance
	for _, inst := range s.instances {
		if schedulerMatchesPlugin(inst.Manifest, name) {
			target = inst
			break
		}
	}
	s.mu.Unlock()
	if target == nil {
		return false
	}
	target.enqueue(fn)
	return true
}

// CallByName 是宿主侧的直接工具调用（如 TWC planner）：接受短名或 publisher/name，按最高版本按需打开后调用。
// 与 CallDependency 不同，它不是插件发起的，没有依赖边限制；调用方（宿主）负责权限与审计。
func (s *Scheduler) CallByName(ctx context.Context, name, tool string, in json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	all := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		all = append(all, inst)
	}
	s.mu.Unlock()
	var target *Instance
	var best manifest.Version
	for _, inst := range all {
		if !schedulerMatchesPlugin(inst.Manifest, name) {
			continue
		}
		v, err := manifest.ParseVersion(inst.Manifest.Declared.Version)
		if err != nil {
			continue
		}
		if target == nil || v.Compare(best) > 0 {
			target, best = inst, v
		}
	}
	if target == nil {
		return nil, fmt.Errorf("scheduler: 未找到插件 %s", name)
	}
	if err := s.Open(ctx, target.ID); err != nil {
		return nil, err
	}
	return s.Call(ctx, target.ID, tool, in)
}

// CallDependency 按依赖边调用另一个插件（M22）：要求目标在调用方声明的依赖边内，
// 目标按需打开（含硬依赖闭包），再进行工具调用。capability 的 plugin.call 权限由上层先查。
func (s *Scheduler) CallDependency(ctx context.Context, callerName, targetName, tool string, in json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil, ErrStopped
	}
	all := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		all = append(all, inst)
	}
	s.mu.Unlock()
	var caller *Instance
	for _, inst := range all {
		if strings.EqualFold(manifest.PluginID(inst.Manifest), callerName) || inst.Manifest.Declared.Name == callerName {
			caller = inst
			break
		}
	}
	if caller == nil {
		return nil, fmt.Errorf("scheduler: 未找到调用方插件 %s", callerName)
	}
	if st := caller.Status(); st.State != StateRunning {
		return nil, fmt.Errorf("scheduler: 调用方插件 %s 未运行", callerName)
	}
	var dep *manifest.Dependency
	for i := range caller.Manifest.Declared.Dependencies.Hard {
		if schedulerDepMatches(caller.Manifest.Declared.Dependencies.Hard[i].Name, targetName) {
			dep = &caller.Manifest.Declared.Dependencies.Hard[i]
			break
		}
	}
	if dep == nil {
		for i := range caller.Manifest.Declared.Dependencies.Soft {
			if schedulerDepMatches(caller.Manifest.Declared.Dependencies.Soft[i].Name, targetName) {
				dep = &caller.Manifest.Declared.Dependencies.Soft[i]
				break
			}
		}
	}
	if dep == nil {
		return nil, fmt.Errorf("scheduler: 插件 %s 调用 %s 不在已声明的依赖边内", callerName, targetName)
	}
	r, err := manifest.ParseRange(dep.VersionRange)
	if err != nil {
		return nil, fmt.Errorf("scheduler: 依赖范围非法: %w", err)
	}
	var target *Instance
	var best manifest.Version
	for _, inst := range all {
		if !schedulerMatchesPlugin(inst.Manifest, targetName) {
			continue
		}
		v, err := manifest.ParseVersion(inst.Manifest.Declared.Version)
		if err != nil || !r.Contains(v) {
			continue
		}
		if target == nil || v.Compare(best) > 0 {
			target, best = inst, v
		}
	}
	if target == nil {
		return nil, fmt.Errorf("scheduler: 未找到满足依赖 %s 的已安装目标插件", targetName)
	}
	if target.ID == caller.ID {
		return nil, fmt.Errorf("scheduler: 插件不能调用自己 %s", callerName)
	}
	declaredTool := false
	for _, t := range target.Manifest.Declared.Tools {
		if t.Name == tool {
			declaredTool = true
			break
		}
	}
	if tool == "__truss_event" || !declaredTool {
		return nil, fmt.Errorf("scheduler: 目标插件 %s 未声明可调用工具 %q", targetName, tool)
	}
	if err := s.Open(ctx, target.ID); err != nil {
		return nil, err
	}
	return s.Call(ctx, target.ID, tool, in)
}

// Call 调用一个运行中插件的工具，并刷新它的 lastUsed（工作流插件节点将通过这里调用）。
func (s *Scheduler) Call(ctx context.Context, id, method string, in json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	inst, ok := s.instances[id]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("scheduler: 未找到插件 %s", id)
	}
	if st := inst.Status(); st.State != StateRunning {
		return nil, fmt.Errorf("scheduler: 插件 %s 未运行（%s）", id, st.State)
	}
	inst.touch(time.Now())
	inst.beginCall()
	out, err := inst.Runtime.Call(ctx, method, in)
	inst.endCall()
	inst.touch(time.Now())
	// 自订阅事件等在本次调用返回后、向调用方返回前同步 drain，避免同步重入也避免被下一个节点抢占。
	for _, fn := range inst.drainPending() {
		fn()
	}
	return out, err
}

// Close 关闭一个插件，并连同所有（传递）依赖它的 running 插件一起停止（先停依赖方）。
func (s *Scheduler) Close(ctx context.Context, id string) error {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return ErrStopped
	}
	if _, ok := s.instances[id]; !ok {
		s.mu.Unlock()
		return fmt.Errorf("scheduler: 未找到插件 %s", id)
	}
	instances := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		instances = append(instances, inst)
	}
	layers := s.layers
	s.mu.Unlock()
	stopSet := dependentClosure(instances, id)
	var errs []error
	for li := len(layers) - 1; li >= 0; li-- {
		for _, lid := range layers[li] {
			inst := s.instances[lid]
			if !stopSet[inst.ID] {
				continue
			}
			if st := inst.Status(); st.State != StateRunning {
				continue
			}
			if err := inst.Runtime.Stop(ctx); err != nil {
				inst.set(StateFailed, err)
				errs = append(errs, fmt.Errorf("停止 %s 失败: %w", inst.ID, err))
				continue
			}
			inst.set(StateStopped, nil)
		}
	}
	return errors.Join(errs...)
}

// ReapIdle 停止空闲超过 idleTimeout 的 running 实例；若某个空闲实例仍有非空闲的 running 依赖方，则不回收它。
func (s *Scheduler) ReapIdle(ctx context.Context) []string {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	s.mu.Lock()
	if s.stopped || s.idleTimeout <= 0 {
		s.mu.Unlock()
		return nil
	}
	instances := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		instances = append(instances, inst)
	}
	layers := s.layers
	s.mu.Unlock()
	now := time.Now()
	cand := map[string]bool{}
	for _, inst := range instances {
		if inst.Status().State == StateRunning && !inst.busy() && now.Sub(inst.usedAt()) > s.idleTimeout {
			cand[inst.ID] = true
		}
	}
	if len(cand) == 0 {
		return nil
	}
	for cid := range cand {
		deps := dependentClosure(instances, cid)
		for _, inst := range instances {
			if inst.Status().State == StateRunning && !cand[inst.ID] && deps[inst.ID] {
				delete(cand, cid)
				break
			}
		}
	}
	var stopped []string
	for li := len(layers) - 1; li >= 0; li-- {
		for _, lid := range layers[li] {
			if !cand[lid] {
				continue
			}
			inst := s.instances[lid]
			if err := inst.Runtime.Stop(ctx); err != nil {
				inst.set(StateFailed, err)
				continue
			}
			inst.set(StateStopped, nil)
			stopped = append(stopped, lid)
		}
	}
	return stopped
}

// dependentClosure 返回 id 本身以及所有直接/传递硬依赖它的实例 ID。
func dependentClosure(instances []*Instance, id string) map[string]bool {
	out := map[string]bool{id: true}
	changed := true
	for changed {
		changed = false
		for _, inst := range instances {
			if out[inst.ID] {
				continue
			}
			for _, dep := range inst.Manifest.Declared.Dependencies.Hard {
				r, err := manifest.ParseRange(dep.VersionRange)
				if err != nil {
					continue
				}
				for other := range out {
					o := findInstance(instances, other)
					if o == nil || (o.Manifest.Declared.Name != dep.Name && !strings.EqualFold(manifest.PluginID(o.Manifest), dep.Name)) {
						continue
					}
					v, verr := manifest.ParseVersion(o.Manifest.Declared.Version)
					if verr == nil && r.Contains(v) {
						out[inst.ID] = true
						changed = true
					}
				}
			}
		}
	}
	return out
}

func findInstance(instances []*Instance, id string) *Instance {
	for _, i := range instances {
		if i.ID == id {
			return i
		}
	}
	return nil
}

// startLayer 并发启动一层，等全部完成后再交给上一层。
func (s *Scheduler) startLayer(ctx context.Context, layer []string) error {
	errs := make([]error, len(layer))
	var wg sync.WaitGroup

	for i, id := range layer {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			errs[i] = s.startOne(ctx, s.instances[id])
		}(i, id)
	}
	wg.Wait()

	return errors.Join(errs...)
}

// startOne 启动并探活一个插件。
func (s *Scheduler) startOne(ctx context.Context, inst *Instance) error {
	if inst == nil {
		return nil
	}
	inst.mu.Lock()
	st := inst.state
	rt := inst.Runtime
	inst.mu.Unlock()
	// 运行时是一次性对象（Exec/Wasm/Python 的 Stop 后不能再 Start）：
	// Close/ReapIdle 后再 Open 必须用 factory 重新构造，而不是复用已停止的 Runtime。
	if rt == nil {
		// 构造阶段就失败/缺依赖阻塞的实例没有运行时（CR-049）：不尝试恢复。
		return nil
	}
	if st == StateStopped || st == StateFailed {
		_ = rt.Stop(context.WithoutCancel(ctx))
		newRT, ferr := s.factory(inst.Manifest)
		if ferr != nil {
			inst.set(StateFailed, ferr)
			return fmt.Errorf("为 %s 重建运行时失败: %w", inst.ID, ferr)
		}
		inst.mu.Lock()
		inst.Runtime = newRT
		inst.mu.Unlock()
	}
	timeout := s.startTimeout
	if p, ok := inst.Runtime.(interface{ StartTimeout() time.Duration }); ok && p.StartTimeout() > 0 {
		timeout = p.StartTimeout() // 例如 Python 首次 venv/pip 安装可能超过默认 10s
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	inst.mu.Lock()
	inst.startCancel = cancel
	inst.mu.Unlock()
	defer func() { inst.mu.Lock(); inst.startCancel = nil; inst.mu.Unlock() }()

	if err := inst.Runtime.Start(runCtx); err != nil {
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if stopped {
			inst.set(StateStopped, nil)
			return ErrStopped
		}
		inst.set(StateFailed, err)
		return fmt.Errorf("启动 %s 失败: %w", inst.ID, err)
	}

	// 进程起来了不等于能用：健康检查不过就当启动失败处理，
	// 否则上层会拿到一个"已启动但一调就报错"的插件。
	if err := inst.Runtime.Health(runCtx); err != nil {
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		_ = inst.Runtime.Stop(context.WithoutCancel(ctx))
		if stopped {
			inst.set(StateStopped, nil)
			return ErrStopped
		}
		inst.set(StateFailed, err)
		return fmt.Errorf("%s 健康检查失败: %w", inst.ID, err)
	}

	// 启动期间可能已经被 Stop：检查与置位必须在同一把锁里完成，
	// 否则"检查通过 → Stop 跑完 → 再置 running"的窗口仍然存在（CR-047）。
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		_ = inst.Runtime.Stop(context.WithoutCancel(ctx))
		inst.set(StateStopped, nil)
		return ErrStopped
	}
	inst.set(StateRunning, nil)
	inst.touch(time.Now())
	s.mu.Unlock()

	return nil
}

// Stop 按层逆序停止全部插件。可重复调用。
func (s *Scheduler) Stop(ctx context.Context) error {
	// 先在锁内置 stopped，再 cancel 所有启动中的 Start（例如懒 Python venv/pip）：
	// 顺序反了会出现「Start 已因 cancel 返回 ctx.Err，但检查 s.stopped 时仍为 false」的竞态，
	// Start 会把停止误报成 context canceled（CR-198 race 回归）。
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	for _, inst := range s.instances {
		inst.mu.Lock()
		c := inst.startCancel
		inst.mu.Unlock()
		if c != nil {
			c()
		}
	}
	s.mu.Unlock()
	s.openMu.Lock()
	defer s.openMu.Unlock()
	s.mu.Lock()
	layers := s.layers
	s.mu.Unlock()

	var errs []error
	// 逆序：先停依赖别人的，再停被依赖的。
	// 反过来会让「还在被调用」的插件先消失，日志里全是不必要的调用失败。
	for i := len(layers) - 1; i >= 0; i-- {
		errs = append(errs, s.stopLayer(ctx, layers[i])...)
	}
	return errors.Join(errs...)
}

func (s *Scheduler) stopLayer(ctx context.Context, layer []string) []error {
	errs := make([]error, len(layer))
	var wg sync.WaitGroup

	for i, id := range layer {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			inst := s.instances[id]

			inst.mu.Lock()
			state := inst.state
			inst.mu.Unlock()

			// 没跑起来的不用停：pending 从未 Start，failed 已在失败路径清理过。
			if state != StateRunning {
				return
			}
			if err := inst.Runtime.Stop(ctx); err != nil {
				errs[i] = fmt.Errorf("停止 %s 失败: %w", id, err)
				inst.set(StateFailed, err)
				return
			}
			inst.set(StateStopped, nil)
		}(i, id)
	}
	wg.Wait()
	return errs
}

// StopOne 停止单个插件。
//
// 卸载前必须调用它：产物文件被运行中的进程占用时，删除会失败
// （Windows 上尤其明显）。
func (s *Scheduler) StopOne(ctx context.Context, id string) error {
	s.mu.Lock()
	inst, ok := s.instances[id]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("scheduler: 未找到插件 %s", id)
	}

	inst.mu.Lock()
	state := inst.state
	inst.mu.Unlock()
	if state != StateRunning {
		return nil // 没在跑，无需停止
	}

	if err := inst.Runtime.Stop(ctx); err != nil {
		inst.set(StateFailed, err)
		return fmt.Errorf("停止 %s 失败: %w", id, err)
	}
	inst.set(StateStopped, nil)
	return nil
}

// Status 返回按层、按 ID 排序的状态快照。
func (s *Scheduler) Status() []Status {
	s.mu.Lock()
	instances := make([]*Instance, 0, len(s.instances))
	for _, inst := range s.instances {
		instances = append(instances, inst)
	}
	s.mu.Unlock()

	out := make([]Status, 0, len(instances))
	for _, inst := range instances {
		out = append(out, inst.Status())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Layer != out[j].Layer {
			return out[i].Layer < out[j].Layer
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Layers 返回分层结果（调试与测试用）。
func (s *Scheduler) Layers() [][]string {
	out := make([][]string, len(s.layers))
	for i, l := range s.layers {
		out[i] = append([]string(nil), l...)
	}
	return out
}

// blockedByDeps 找出硬依赖闭包不满足的插件（M21 激活期依赖检查）。
// 返回 nodeID → 原因；依赖未安装/版本不满足，或其候选全部被阻塞，都算不可用。
func blockedByDeps(ms []*manifest.Manifest) map[string]string {
	blocked := map[string]string{}
	type cand struct {
		id  string
		ver manifest.Version
	}
	byName := map[string][]cand{}
	for _, m := range ms {
		v, err := manifest.ParseVersion(m.Declared.Version)
		if err != nil {
			continue
		}
		id := manifest.NodeIDFor(m)
		byName[m.Declared.Name] = append(byName[m.Declared.Name], cand{id: id, ver: v})
		if pid := manifest.PluginID(m); pid != m.Declared.Name {
			byName[pid] = append(byName[pid], cand{id: id, ver: v})
		}
	}
	for {
		changed := false
		for _, m := range ms {
			id := manifest.NodeIDFor(m)
			if _, ok := blocked[id]; ok {
				continue
			}
			for _, dep := range m.Declared.Dependencies.Hard {
				r, err := manifest.ParseRange(dep.VersionRange)
				if err != nil {
					continue
				}
				ok := false
				for _, c := range byName[dep.Name] {
					if !r.Contains(c.ver) {
						continue
					}
					if _, b := blocked[c.id]; b {
						continue
					}
					ok = true
					break
				}
				if !ok {
					blocked[id] = fmt.Sprintf("激活检查失败：硬依赖 %q（%s）未安装或版本不满足", dep.Name, dep.VersionRange)
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	return blocked
}

// findByNodeID 在清单集合里找 id 对应的那一份。
func findByNodeID(ms []*manifest.Manifest, id string) *manifest.Manifest {
	for _, m := range ms {
		if manifest.NodeIDFor(m) == id {
			return m
		}
	}
	return nil
}
