// 本文件（runtime.go）：Host 项目 runtime 的 generation 生命周期与项目 runtime 快照。
//
// RuntimeManager 以泛型 runtime 值 + 回调端口工作；stack 仍负责真正的 fork、capability
// 装配与 scheduler 启动/停止，host 负责锁内的缓存判定、generation 重试和失效。
//
// truss: v2.7.5-alpha

package host

import (
	"context"
	"fmt"
)

// RuntimeHooks are the caller-provided operations for one project runtime type.
type RuntimeHooks[T any] struct {
	// Valid reports whether cached rt matches pc.RuntimeGen (invalid/stale when false).
	Valid func(pc *ProjectContext[T], rt T) bool
	// Stop stops an existing runtime (must tolerate zero values).
	Stop func(ctx context.Context, rt T)
	// Build builds a new runtime; called without the registry lock.
	Build func(ctx context.Context, pc *ProjectContext[T]) (T, error)
	// Prepare runs under the registry lock before a rebuild (approval manager repair).
	Prepare func(pc *ProjectContext[T])
	// SetRuntimeGen stamps a built runtime with the generation it was built for.
	SetRuntimeGen func(rt T, gen uint64)
}

// RuntimeManager binds one RuntimeHooks set to the project registry.
type RuntimeManager[T any] struct {
	Registry *ProjectRegistry[T]
	Hooks    RuntimeHooks[T]
}

// Get returns the cached project runtime or builds/replaces it with the CR-278 retry loop.
// A per-project build mutex makes this single-flight across all callers (UI, workflow, MCP):
// concurrent Gets wait and re-check the cache instead of starting a second Build/Stop.
// The old runtime is cleared before Stop and never reinstalled on a failed build.
func (m *RuntimeManager[T]) Get(ctx context.Context, pc *ProjectContext[T]) (T, error) {
	var zero T
	m.Registry.Lock()
	if pc.retired {
		m.Registry.Unlock()
		return zero, fmt.Errorf("%w: %s", ErrProjectNotRegistered, pc.ID)
	}
	if m.Hooks.Valid(pc, pc.Runtime) {
		rt := pc.Runtime
		m.Registry.Unlock()
		return rt, nil
	}
	m.Registry.Unlock()
	// Only one goroutine may Stop/Build this project's runtime. Other callers
	// block here and re-check Valid after the builder finishes or fails.
	pc.runtimeBuildMu.Lock()
	defer pc.runtimeBuildMu.Unlock()
	for {
		m.Registry.Lock()
		if pc.retired {
			m.Registry.Unlock()
			return zero, fmt.Errorf("%w: %s", ErrProjectNotRegistered, pc.ID)
		}
		if m.Hooks.Valid(pc, pc.Runtime) {
			rt := pc.Runtime
			m.Registry.Unlock()
			return rt, nil
		}
		gen := pc.RuntimeGen
		if m.Hooks.Prepare != nil {
			m.Hooks.Prepare(pc)
		}
		old := pc.Runtime
		// Stop the old runtime before building the replacement, and clear the
		// cache slot first: if Build fails, pc.Runtime must not still point at
		// the already-stopped runtime (Valid might otherwise return it again).
		pc.Runtime = zero
		m.Registry.Unlock()
		m.Hooks.Stop(ctx, old)
		rt, err := m.Hooks.Build(ctx, pc)
		if err != nil {
			return zero, err
		}
		m.Registry.Lock()
		// 项目在 Build 期间被注销：丢弃并停止新 runtime，绝不装回已退役的上下文。
		if pc.retired {
			m.Registry.Unlock()
			m.Hooks.Stop(ctx, rt)
			return zero, fmt.Errorf("%w: %s", ErrProjectNotRegistered, pc.ID)
		}
		// CR-278：build 期间发生 reload/spec/stopAll invalidation，丢弃这次构建的旧快照并重试。
		if pc.RuntimeGen != gen {
			m.Registry.Unlock()
			m.Hooks.Stop(ctx, rt)
			continue
		}
		pc.Runtime = rt
		m.Hooks.SetRuntimeGen(rt, gen)
		m.Registry.Unlock()
		return rt, nil
	}
}

// Invalidate bumps every project's desired runtime generation.
func (m *RuntimeManager[T]) Invalidate() {
	m.Registry.Lock()
	defer m.Registry.Unlock()
	for _, pc := range m.Registry.ProjectsLocked() {
		pc.RuntimeGen++
	}
}

// Runtimes returns runtime snapshots while holding the registry lock; include filters (pc, rt).
// include runs under Registry.Lock and therefore must not call other Registry locking methods.
func (m *RuntimeManager[T]) Runtimes(include func(pc *ProjectContext[T], rt T) bool) []T {
	m.Registry.Lock()
	defer m.Registry.Unlock()
	var out []T
	for _, pc := range m.Registry.ProjectsLocked() {
		if include(pc, pc.Runtime) {
			out = append(out, pc.Runtime)
		}
	}
	return out
}
