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
	"errors"
	"fmt"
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
