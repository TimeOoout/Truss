// 本文件（bus.go）：app 层事件总线动作 —— 能力检查 + broker 注册/投递（M22 SDK 事件总线）。
//
// truss: v2.1.0-alpha
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/support/bus"
)

// busSubscribe 注册 caller 对 topic 的订阅（要求声明/白名单允许 bus.subscribe）。
func (s *stack) busSubscribe(_ context.Context, caller, topic string) error {
	h := s.hostNow()
	if h == nil {
		return fmt.Errorf("能力网关未就绪")
	}
	if err := h.Allow(caller, capability.BusSubscribe); err != nil {
		return err
	}
	if s.events == nil {
		s.events = bus.New()
	}
	return s.events.Subscribe(caller, topic)
}

// busPublish 把事件同步投递给 topic 的所有订阅插件（要求 bus.publish）。
// 每个订阅者通过 scheduler.CallByName 调其保留工具 __truss_event；某个订阅者失败不影响其它订阅者，错误合并返回。
func (s *stack) busPublish(ctx context.Context, caller, topic string, data json.RawMessage) error {
	h := s.hostNow()
	if h == nil {
		return fmt.Errorf("能力网关未就绪")
	}
	depth := capability.CallDepth(ctx)
	if rd := runtime.CallDepth(ctx); rd > depth {
		depth = rd
	} // httpapi 用 capability key，wasm/scheduler 用 runtime key
	if depth >= capability.MaxPluginCallDepth {
		return fmt.Errorf("bus: 事件投递深度超过上限 %d，拒绝可能的发布环", capability.MaxPluginCallDepth)
	}
	if err := h.Allow(caller, capability.BusPublish); err != nil {
		return err
	}
	if err := bus.ValidateTopic(topic); err != nil {
		return err
	}
	if len(data) == 0 {
		data = json.RawMessage("null")
	}
	if !json.Valid(data) {
		return fmt.Errorf("bus: data 必须是合法 JSON")
	}
	if s.events == nil {
		return nil
	}
	subs := s.events.Subscribers(topic)
	if len(subs) == 0 {
		return nil
	}
	sched := s.schedNow()
	if sched == nil {
		return fmt.Errorf("调度器未就绪")
	}
	payload, err := json.Marshal(map[string]any{"topic": topic, "data": data})
	if err != nil {
		return err
	}
	childCtx := runtime.WithCallDepth(ctx, depth+1)
	var errs []error
	for _, sub := range subs {
		// 订阅必须仍然拥有 bus.subscribe（升级后去掉能力/白名单撤销后不再投递）；不通过时跳过。
		if err := h.Allow(sub, capability.BusSubscribe); err != nil {
			continue
		}
		if sub == caller {
			// 自订阅：排队到本次调用返回后、workflow 下一节点启动前 drain（AfterCallByName），
			// 避免当前工具同步重入同一实例。独立超时 + 失败审计。
			if !sched.AfterCallByName(sub, func() {
				dctx, cancel := context.WithTimeout(runtime.WithoutWasmCallMarker(context.WithoutCancel(childCtx)), 30*time.Second)
				defer cancel()
				if _, derr := sched.CallByName(dctx, sub, bus.EventToolName, payload); derr != nil && s.logf != nil {
					s.logf("bus.publish.delivery.failed", map[string]any{"subscriber": sub, "topic": topic, "error": derr.Error()})
				}
			}) {
				errs = append(errs, fmt.Errorf("投递给 %s 排队失败", sub))
			}
			continue
		}
		if _, err := sched.CallByName(childCtx, sub, bus.EventToolName, payload); err != nil {
			errs = append(errs, fmt.Errorf("投递给 %s 失败: %w", sub, err))
		}
	}
	return errors.Join(errs...)
}
