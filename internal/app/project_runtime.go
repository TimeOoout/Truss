// 本文件（project_runtime.go）：M35 项目级 runtime stack + 按插件 token 的 capability 路由。
//
// 每个项目有自己的 scheduler/host/tokens/runMu；全局 HTTP 端点按插件 token 找到对应项目 stack。
//
// truss: v2.5.5-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/TimeOoout/truss/internal/httpapi"
)

// projectRuntime 为项目创建独立 runtime stack（含自己的 scheduler/host/tokens）。
func (s *stack) projectRuntime(ctx context.Context, pc *projectContext) (*stack, error) {
	for {
		s.projectsMu.Lock()
		if pc.Runtime != nil && !pc.RuntimeStale {
			rt := pc.Runtime
			s.projectsMu.Unlock()
			return rt, nil
		}
		gen := pc.RuntimeGen
		if !approvalManagerMatches(pc.Spec, pc.Approvals) {
			pc.Approvals = s.newProjectApprovalManager(pc, pc.Spec)
		}
		old := pc.Runtime
		s.projectsMu.Unlock()
		if old != nil {
			if sched := old.schedNow(); sched != nil {
				_ = sched.Stop(ctx)
			}
		}
		rt, err := s.buildProjectRuntime(ctx, pc)
		if err != nil {
			return nil, err
		}
		s.projectsMu.Lock()
		// CR-278：build 期间发生 reload/spec/stopAll invalidation，丢弃这次构建的旧快照并重试。
		if pc.RuntimeGen != gen {
			s.projectsMu.Unlock()
			if sched := rt.schedNow(); sched != nil {
				_ = sched.Stop(ctx)
			}
			continue
		}
		pc.Runtime = rt
		pc.RuntimeStale = false
		s.projectsMu.Unlock()
		return rt, nil
	}
}

func (s *stack) buildProjectRuntime(ctx context.Context, pc *projectContext) (*stack, error) {
	s.projectsMu.Lock()
	snapshot := &projectContext{
		Root: pc.Root, PjDir: pc.PjDir, ID: pc.ID, Token: pc.Token, Spec: pc.Spec, WS: pc.WS,
		WorkspaceConfigDir: pc.WorkspaceConfigDir, WorkspaceShared: pc.WorkspaceShared, Approvals: pc.Approvals,
	}
	s.projectsMu.Unlock()
	rt := s.forkForProject(snapshot)
	rt.ownContext = pc
	rt.capDeps = s.capDeps
	rt.capDeps.Host = hostProxy{rt}
	rt.capDeps.HostForToken = nil
	rt.capDeps.CallPlugin = rt.callPlugin
	rt.capDeps.CallPluginForToken = nil
	rt.capDeps.BusPublish = rt.busPublish
	rt.capDeps.BusSubscribe = rt.busSubscribe
	rt.capDeps.BusPublishForToken = nil
	rt.capDeps.BusSubscribeForToken = nil
	rt.capDeps.Approvals = snapshot.Approvals
	if err := rt.load(ctx); err != nil {
		return nil, fmt.Errorf("加载项目插件 runtime 失败: %w", err)
	}
	return rt, nil
}

// refreshProjectRuntimes 在全局插件安装/卸载后标记已缓存项目 runtime 过期；
// 不等待 active run 的 runMu，也不在锁内 Stop（CR-231/249）：下次该项目的 run 在 project RunMu 下重建。
func (s *stack) refreshProjectRuntimes(ctx context.Context) error {
	s.invalidateProjectRuntimes()
	return nil
}

// invalidateProjectRuntimes 递增 generation 并使所有项目 runtime 失效；新 run 会重试 build（CR-278/286）。
func (s *stack) invalidateProjectRuntimes() {
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	for _, pc := range s.projects {
		pc.RuntimeGen++
		if pc.Runtime != nil {
			pc.RuntimeStale = true
		}
	}
}

// stackForPluginToken 解析插件 token 所属的 stack（项目 runtime 或主 stack）。
func (s *stack) stackForPluginToken(token string) *stack {
	s.projectsMu.Lock()
	var runtimes []*stack
	for _, pc := range s.projects {
		if pc.Runtime != nil && (!pc.RuntimeStale || pc.Runtime.hasActiveRuns()) {
			runtimes = append(runtimes, pc.Runtime)
		}
	}
	s.projectsMu.Unlock()
	for _, rt := range runtimes {
		rt.mu.RLock()
		_, ok := rt.ctl[token]
		rt.mu.RUnlock()
		if ok {
			return rt
		}
	}
	s.mu.RLock()
	_, ok := s.ctl[token]
	s.mu.RUnlock()
	if ok {
		return s
	}
	return nil
}

// runtimeStacks 返回已创建的项目 runtime 快照（供停止/回收/关闭统一生命周期使用）。
func (s *stack) runtimeStacks() []*stack {
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	var out []*stack
	for _, pc := range s.projects {
		if pc.Runtime != nil {
			out = append(out, pc.Runtime)
		}
	}
	return out
}

func (s *stack) hostForPluginToken(token string) httpapi.CapabilityHost {
	if rt := s.stackForPluginToken(token); rt != nil {
		return hostProxy{rt}
	}
	return nil
}

func (s *stack) callPluginForToken(ctx context.Context, token, caller, target, tool string, depth int, input json.RawMessage) (json.RawMessage, error) {
	rt := s.stackForPluginToken(token)
	if rt == nil {
		return nil, fmt.Errorf("令牌无效")
	}
	return rt.callPlugin(ctx, caller, target, tool, depth, input)
}

func (s *stack) busPublishForToken(ctx context.Context, token, caller, topic string, data json.RawMessage) error {
	rt := s.stackForPluginToken(token)
	if rt == nil {
		return fmt.Errorf("令牌无效")
	}
	return rt.busPublish(ctx, caller, topic, data)
}

func (s *stack) busSubscribeForToken(ctx context.Context, token, caller, topic string) error {
	rt := s.stackForPluginToken(token)
	if rt == nil {
		return fmt.Errorf("令牌无效")
	}
	return rt.busSubscribe(ctx, caller, topic)
}
