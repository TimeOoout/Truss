// 本文件（python_lazy.go）：把 Python 插件 venv/pip 准备延迟到 Scheduler.Open/Start（CR-127）。
//
// 构造阶段 factory 只解析解释器返回 lazyPythonRuntime；第一次 Start 才运行 prepare（可能需要网络/十几秒）。
// StartTimeout 让调度器给首次 venv 安装足够时间（默认 10 分钟），其它插件仍是默认 10s。
//
// truss: v2.2.0-alpha
package app

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/runtime"
)

type lazyPythonRuntime struct {
	mu      sync.Mutex
	name    string
	prepare func(context.Context) (runtime.Runtime, error)
	rt      runtime.Runtime
}

func (l *lazyPythonRuntime) StartTimeout() time.Duration { return 10 * time.Minute }

func (l *lazyPythonRuntime) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rt == nil {
		rt, err := l.prepare(ctx)
		if err != nil {
			return err
		}
		if err := rt.Start(ctx); err != nil {
			_ = rt.Stop(context.WithoutCancel(ctx))
			return err
		}
		l.rt = rt
		return nil
	}
	return l.rt.Start(ctx)
}

func (l *lazyPythonRuntime) Health(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rt == nil {
		return runtime.ErrNotStarted
	}
	return l.rt.Health(ctx)
}

func (l *lazyPythonRuntime) Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rt == nil {
		return nil, runtime.ErrNotStarted
	}
	return l.rt.Call(ctx, method, in)
}

func (l *lazyPythonRuntime) Stop(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	rt := l.rt
	l.rt = nil
	if rt == nil {
		return nil
	}
	return rt.Stop(ctx)
}
