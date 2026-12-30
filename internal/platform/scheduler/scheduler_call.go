// 本文件（scheduler_call.go）：0112 拆分自 scheduler.go。
//
// truss: v2.7.9-alpha

package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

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
