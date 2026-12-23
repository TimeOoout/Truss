// 本文件（pluginruntime.go）：Host 插件 runtime 构建的纯装配阶段（token、scheduler、capability host）。
//
// factory 的 runtime/wasm/python 接线、WASM capability 回调与重载后的指针替换仍在 app stack；
// 这里承接可独立测试的清单→token/scheduler/policy/host 构建。
//
// truss: v2.5.8-alpha

package host

import (
	"fmt"
	"time"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/internal/scheduler"
	"github.com/TimeOoout/truss/twc/project"
)

// PluginTokens is the per-load plugin-name → token and token → plugin-name index.
type PluginTokens struct {
	Tokens map[string]string
	CTL    map[string]string
}

// NewPluginTokens allocates one token per plugin name (duplicates share the first token).
func NewPluginTokens(manifests []*manifest.Manifest) (*PluginTokens, error) {
	out := &PluginTokens{
		Tokens: make(map[string]string, len(manifests)),
		CTL:    make(map[string]string, len(manifests)),
	}
	for _, m := range manifests {
		if _, exists := out.Tokens[m.Declared.Name]; exists {
			continue
		}
		pt, err := NewToken()
		if err != nil {
			return nil, fmt.Errorf("生成插件令牌失败: %w", err)
		}
		out.Tokens[m.Declared.Name] = pt
		out.CTL[pt] = m.Declared.Name
	}
	return out, nil
}

// NewPluginScheduler builds the scheduler with host lifecycle policy:
// continue-on-error, deferred dependency checks, and idle timeout.
func NewPluginScheduler(manifests []*manifest.Manifest, factory func(*manifest.Manifest) (runtime.Runtime, error), idleTimeout time.Duration) (*scheduler.Scheduler, error) {
	return scheduler.New(manifests, factory, scheduler.WithContinueOnError(), scheduler.WithDeferredDependencyCheck(),
		scheduler.WithIdleTimeout(idleTimeout))
}

// NewCapabilityHost builds the capability policy/host for a stack from installed manifests.
func NewCapabilityHost(manifests []*manifest.Manifest, spec *project.ProjectSpec, approvals *capability.ApprovalManager, dataDirs map[string]string, projectRoot string) *capability.Host {
	dataRoot := func(plugin string) (string, error) {
		d, ok := dataDirs[plugin]
		if !ok {
			return "", fmt.Errorf("未知插件 %q", plugin)
		}
		return d, nil
	}
	return capability.NewHost(capability.NewPolicy(manifests,
		capability.WithAllowlist(EffectiveAllowlist(nil, spec)),
		capability.WithApprovals(approvals)), dataRoot,
		capability.WithWorkspaceRoot(""),
		capability.WithProjectRoot(projectRoot))
}
