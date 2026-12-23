// 本文件（plugin_call.go）：plugin.call 的 app 层实现：能力检查 + 调度器依赖边调用（M22）。
//
// truss: v2.0.0-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// callPlugin 是 httpapi /v1/plugin/call 注入的动作：caller 由调用方令牌解析，target 是插件短名。
func (s *stack) callPlugin(ctx context.Context, caller, target, tool string, depth int, input json.RawMessage) (json.RawMessage, error) {
	if depth < 1 || depth > capability.MaxPluginCallDepth {
		return nil, fmt.Errorf("插件调用嵌套超过深度上限 %d", capability.MaxPluginCallDepth)
	}
	h := s.hostNow()
	if h == nil {
		return nil, fmt.Errorf("能力网关未就绪")
	}
	if err := h.Allow(caller, capability.PluginCall); err != nil {
		return nil, err
	}
	sched := s.schedNow()
	if sched == nil {
		return nil, fmt.Errorf("调度器未就绪")
	}
	return sched.CallDependency(runtime.WithCallDepth(ctx, depth), caller, target, tool, input)
}
