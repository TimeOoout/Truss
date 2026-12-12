package app

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/internal/scheduler"
)

// stack 持有所有"随安装/卸载变化"的状态。
//
// 启动时 app 会把清单、能力策略、令牌映射、调度器一次性建好；
// 如果安装/卸载只改注册表，这四样就都停在旧快照上（CR-051）。
// 把它们收进一个可重建的对象，安装后整体重建一次即可。
type stack struct {
	mu sync.RWMutex

	reg      *registry.Registry
	hostAddr string
	logf     func(event string, fields map[string]any)

	sched  *scheduler.Scheduler
	host   *capability.Host
	ctl    map[string]string // token -> plugin
	tokens map[string]string // plugin -> token
}

// newStack 构造一个尚未加载任何插件的栈。
func newStack(reg *registry.Registry, hostAddr string,
	logf func(string, map[string]any)) *stack {
	return &stack{
		reg:      reg,
		hostAddr: hostAddr,
		logf:     logf,
		ctl:      map[string]string{},
		tokens:   map[string]string{},
	}
}

// hostNow / pluginsNow 供 HTTP 层每次请求读取"当前"值。
func (s *stack) hostNow() *capability.Host {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.host
}

func (s *stack) pluginsNow() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ctl
}

// schedNow 返回当前调度器（卸载前需要先停单个插件）。
func (s *stack) schedNow() *scheduler.Scheduler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sched
}

// load 按注册表重建整套运行时状态（不启动）。
//
// 会先停掉旧的调度器：安装/卸载是低频操作，重建比热插拔单实例简单得多。
func (s *stack) load(ctx context.Context) error {
	s.mu.Lock()
	old := s.sched
	s.mu.Unlock()
	if old != nil {
		_ = old.Stop(context.WithoutCancel(ctx))
	}

	manifests, dirs, pluginDirs, err := loadInstalled(s.reg)
	if err != nil {
		return fmt.Errorf("读取已安装插件失败: %w", err)
	}

	tokens := make(map[string]string, len(manifests))
	ctl := make(map[string]string, len(manifests))

	factory := func(m *manifest.Manifest) (runtime.Runtime, error) {
		name := m.Declared.Name
		pt := newToken()
		tokens[name] = pt
		ctl[pt] = name

		return runtime.NewExecFromManifest(m,
			runtime.WithWorkDir(pluginDirs[name], dirs[name]),
			runtime.WithToken(pt),
			runtime.WithEnv(
				"TRUSS_HOST_ADDR="+s.hostAddr,
				"TRUSS_HOST_TOKEN="+pt,
			),
		)
	}

	sched, err := scheduler.New(manifests, factory, scheduler.WithContinueOnError())
	if err != nil {
		return fmt.Errorf("构造调度器失败: %w", err)
	}

	dataRoot := func(plugin string) (string, error) {
		d, ok := dirs[plugin]
		if !ok {
			return "", fmt.Errorf("未知插件 %q", plugin)
		}
		return d, nil
	}

	s.mu.Lock()
	s.sched = sched
	s.host = capability.NewHost(capability.NewPolicy(manifests), dataRoot)
	s.tokens = tokens
	s.ctl = ctl
	s.mu.Unlock()
	return nil
}

// start 启动当前调度器。失败只记录，不阻断框架。
func (s *stack) start(ctx context.Context) {
	s.mu.RLock()
	sched := s.sched
	s.mu.RUnlock()
	if sched == nil {
		return
	}
	if err := sched.Start(ctx); err != nil {
		if s.logf != nil {
			s.logf("plugin.start.failed", map[string]any{"error": err.Error()})
		}
	}
}

// reload 是安装/卸载之后调用的完整重建：load + start。
func (s *stack) reload(ctx context.Context) error {
	if err := s.load(ctx); err != nil {
		return err
	}
	s.start(ctx)
	return nil
}

// stop 在框架退出时停掉当前调度器。
func (s *stack) stop(ctx context.Context) {
	s.mu.RLock()
	sched := s.sched
	s.mu.RUnlock()
	if sched != nil {
		_ = sched.Stop(context.WithoutCancel(ctx))
	}
}

// hostProxy 让 HTTP 层始终使用"当前"的能力宿主。
//
// router 只在启动时构造一次，没法跟着栈重建；代理把读取推迟到每次调用。
type hostProxy struct{ st *stack }

func (p hostProxy) Read(plugin, path string) ([]byte, error) {
	return p.st.hostNow().Read(plugin, path)
}

func (p hostProxy) Write(plugin, path string, data []byte) error {
	return p.st.hostNow().Write(plugin, path, data)
}

func (p hostProxy) Stat(plugin, path string) (os.FileInfo, error) {
	return p.st.hostNow().Stat(plugin, path)
}

func (p hostProxy) List(plugin, path string) ([]os.DirEntry, error) {
	return p.st.hostNow().List(plugin, path)
}
