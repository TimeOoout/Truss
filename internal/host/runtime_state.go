// 本文件（runtime_state.go）：Host 插件 runtime 状态（scheduler/host/令牌 map）的并发安全持有。
//
// Replace 保持 load 的“先构建、后原子替换”契约；调用方拿到旧 scheduler 后在锁外 Stop。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"sync"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/scheduler"
)

// PluginRuntimeState is the current plugin runtime of one stack and the immutable token maps of that load.
type PluginRuntimeState struct {
	mu     sync.RWMutex
	sched  *scheduler.Scheduler
	host   *capability.Host
	ctl    map[string]string
	tokens map[string]string
}

// NewPluginRuntimeState creates an empty plugin runtime state.
func NewPluginRuntimeState() *PluginRuntimeState {
	return &PluginRuntimeState{ctl: map[string]string{}, tokens: map[string]string{}}
}

// Scheduler returns the current scheduler (nil before first load).
func (p *PluginRuntimeState) Scheduler() *scheduler.Scheduler {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.sched
}

// Host returns the current capability host (nil before first load).
func (p *PluginRuntimeState) Host() *capability.Host {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.host
}

// Start starts the current scheduler, if any.
func (p *PluginRuntimeState) Start(ctx context.Context) error {
	sched := p.Scheduler()
	if sched == nil {
		return nil
	}
	return sched.Start(ctx)
}

// Replace atomically installs a successfully built scheduler/host/token set and returns the old scheduler.
func (p *PluginRuntimeState) Replace(sched *scheduler.Scheduler, host *capability.Host, tokens, ctl map[string]string) *scheduler.Scheduler {
	p.mu.Lock()
	old := p.sched
	p.sched = sched
	p.host = host
	p.tokens = tokens
	p.ctl = ctl
	p.mu.Unlock()
	return old
}

// ReplaceAndStop installs a built state and stops the previous scheduler outside the lock.
func (p *PluginRuntimeState) ReplaceAndStop(ctx context.Context, sched *scheduler.Scheduler, host *capability.Host, tokens, ctl map[string]string) {
	if old := p.Replace(sched, host, tokens, ctl); old != nil {
		_ = old.Stop(context.WithoutCancel(ctx))
	}
}

// CTL returns a copy of the token → plugin-name map for this load.
func (p *PluginRuntimeState) CTL() map[string]string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]string, len(p.ctl))
	for k, v := range p.ctl {
		out[k] = v
	}
	return out
}

// HasCTL reports whether token belongs to this runtime state's current load.
func (p *PluginRuntimeState) HasCTL(token string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, ok := p.ctl[token]
	return ok
}
