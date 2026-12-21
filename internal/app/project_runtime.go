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
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	if pc.Runtime != nil {
		return pc.Runtime, nil
	}
	rt := s.forkForProject(pc)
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
	rt.capDeps.Approvals = pc.Approvals
	if err := rt.load(ctx); err != nil {
		return nil, fmt.Errorf("加载项目插件 runtime 失败: %w", err)
	}
	pc.Runtime = rt
	return rt, nil
}

// stackForPluginToken 解析插件 token 所属的 stack（项目 runtime 或主 stack）。
func (s *stack) stackForPluginToken(token string) *stack {
	s.projectsMu.Lock()
	var runtimes []*stack
	for _, pc := range s.projects {
		if pc.Runtime != nil {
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

func (s *stack) hostForPluginToken(token string) httpapi.CapabilityHost {
	if rt := s.stackForPluginToken(token); rt != nil {
		return hostProxy{rt}
	}
	return hostProxy{s}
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
