// 本文件（lazy.go）：把 Python 插件 venv/pip 准备延迟到 Scheduler.Open/Start（CR-127）。
//
// 构造阶段 factory 只解析解释器返回 lazyPythonRuntime；第一次 Start 才运行 prepare（可能需要网络/十几秒）。
// P1 修复：不再在 prepare/Start/Call/Health 全程持锁；Stop 可 cancel 准备中的 ctx 并立即返回。
//
// truss: v2.5.8-alpha
package pythonenv

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// NewLazyRuntime wraps a runtime whose interpreter/venv preparation should run on first Start.
func NewLazyRuntime(name string, prepare func(context.Context) (runtime.Runtime, error)) runtime.Runtime {
	return &lazyPythonRuntime{name: name, prepare: prepare}
}

type lazyPythonRuntime struct {
	mu            sync.Mutex
	name          string
	prepare       func(context.Context) (runtime.Runtime, error)
	rt            runtime.Runtime
	starting      bool
	stopping      bool
	startDone     chan struct{}
	prepareCancel context.CancelFunc
	startErr      error
}

func (l *lazyPythonRuntime) StartTimeout() time.Duration { return 10 * time.Minute }

func (l *lazyPythonRuntime) Start(ctx context.Context) error {
	l.mu.Lock()
	if l.rt != nil {
		rt := l.rt
		l.mu.Unlock()
		return rt.Start(ctx)
	}
	if l.starting {
		done := l.startDone
		l.mu.Unlock()
		select {
		case <-done:
			l.mu.Lock()
			err := l.startErr
			l.mu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if l.stopping {
		l.mu.Unlock()
		return runtime.ErrStopped
	}
	l.starting = true
	l.startDone = make(chan struct{})
	prepCtx, cancel := context.WithCancel(ctx)
	l.prepareCancel = cancel
	l.mu.Unlock()

	var rt runtime.Runtime
	var err error
	defer func() {
		cancel()
		l.mu.Lock()
		l.starting = false
		l.prepareCancel = nil
		stopping := l.stopping
		if err == nil && !stopping {
			l.rt = rt
			l.startErr = nil
		} else {
			if err == nil && stopping {
				err = runtime.ErrStopped
			}
			l.startErr = err
		}
		close(l.startDone)
		l.mu.Unlock()
		if err != nil && rt != nil {
			_ = rt.Stop(context.WithoutCancel(ctx))
		}
	}()

	rt, err = l.prepare(prepCtx)
	if err != nil {
		return err
	}
	err = rt.Start(prepCtx)
	if err != nil {
		return err
	}
	return nil
}

func (l *lazyPythonRuntime) Health(ctx context.Context) error {
	l.mu.Lock()
	rt := l.rt
	l.mu.Unlock()
	if rt == nil {
		return runtime.ErrNotStarted
	}
	return rt.Health(ctx)
}

func (l *lazyPythonRuntime) Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	l.mu.Lock()
	rt := l.rt
	l.mu.Unlock()
	if rt == nil {
		return nil, runtime.ErrNotStarted
	}
	return rt.Call(ctx, method, in)
}

func (l *lazyPythonRuntime) Stop(ctx context.Context) error {
	l.mu.Lock()
	l.stopping = true
	cancel := l.prepareCancel
	rt := l.rt
	l.rt = nil
	l.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if rt == nil {
		return nil
	}
	if err := rt.Stop(ctx); err != nil {
		return fmt.Errorf("stop lazy python runtime: %w", err)
	}
	return nil
}
