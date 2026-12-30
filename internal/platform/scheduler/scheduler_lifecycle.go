// 本文件（scheduler_lifecycle.go）：0112 拆分自 scheduler.go。
//
// truss: v2.7.9-alpha

package scheduler

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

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
