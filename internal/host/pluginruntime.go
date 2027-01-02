// 本文件（pluginruntime.go）：Host 插件 runtime 构建的纯装配阶段（token、scheduler、capability host）。
//
// factory 的 runtime/wasm/python 接线、WASM capability 回调与重载后的指针替换仍在 app stack；
// 这里承接可独立测试的清单→token/scheduler/policy/host 构建。
//
// truss: v2.7.12-alpha

package host

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/pythonenv"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/platform/scheduler"
	"github.com/TimeOoout/truss/internal/services/pluginconfig"
	"github.com/TimeOoout/truss/twc/project"
)

// PluginTokens is the per-load publisher/name → token and token → publisher/name index.
type PluginTokens struct {
	Tokens map[string]string
	CTL    map[string]string
}

// NewPluginTokens allocates one token per publisher-qualified plugin identity.
func NewPluginTokens(manifests []*manifest.Manifest) (*PluginTokens, error) {
	out := &PluginTokens{
		Tokens: make(map[string]string, len(manifests)),
		CTL:    make(map[string]string, len(manifests)),
	}
	for _, m := range manifests {
		key := manifest.PluginID(m)
		if _, exists := out.Tokens[key]; exists {
			continue
		}
		pt, err := NewToken()
		if err != nil {
			return nil, fmt.Errorf("生成插件令牌失败: %w", err)
		}
		out.Tokens[key] = pt
		out.CTL[pt] = key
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
	// 0082/CR-360：生产 runtime 不绑定 workspace 根，也不读取 workspace permissions；
	// 仅项目 permissions 参与能力白名单，workspace: 保持 fail closed。
	return capability.NewHost(capability.NewPolicy(manifests,
		capability.WithAllowlist(EffectiveAllowlist(spec)),
		capability.WithApprovals(approvals)), dataRoot,
		capability.WithProjectRoot(projectRoot))
}

// PluginFactoryDeps are the explicit ports needed to construct plugin runtimes.
type PluginFactoryDeps struct {
	Tokens               map[string]string
	InstanceID           string
	ProjectSpec          *project.ProjectSpec
	HostAddr             string
	ProjectRoot          string
	Logf                 func(string, map[string]any)
	NewRuntime           func(*manifest.Manifest) (runtime.Runtime, error)
	PythonInterpreter    func(context.Context) (string, error)
	PreparePythonRuntime func(context.Context, string, *manifest.Manifest, string) (string, error)
	OpenFileForPlugin    func(string, string, string) (*capability.OpenedFile, error)
	HostNow              func() *capability.Host
	CallPlugin           func(context.Context, string, string, string, int, json.RawMessage) (json.RawMessage, error)
	BusSubscribe         func(context.Context, string, string) error
	BusPublish           func(context.Context, string, string, json.RawMessage) error
	ExecForPlugin        func(string, string, map[string]string) (any, error)
}

// NewPluginRuntimeFactory builds the manifest → runtime factory with the original exec/wasm/python policy.
func NewPluginRuntimeFactory(deps PluginFactoryDeps, dirs, pluginDirs map[string]string) func(*manifest.Manifest) (runtime.Runtime, error) {
	return func(m *manifest.Manifest) (runtime.Runtime, error) {
		key := manifest.PluginID(m)
		name := m.Declared.Name
		pt, ok := deps.Tokens[key]
		if !ok {
			return nil, fmt.Errorf("插件 %s 缺少已分配令牌", name)
		}
		// M23：合并插件默认 → 项目 plugins.<id>.config（workspace 已按 0082 解绑），
		// 通过 TRUSS_PLUGIN_CONFIG 交给插件（sdk.Config() 读取）。
		cfg, cfgErr := pluginconfig.Resolve(m, deps.ProjectSpec)
		if cfgErr != nil {
			return nil, cfgErr
		}
		if deps.NewRuntime != nil {
			return deps.NewRuntime(m)
		}
		opts := []runtime.ExecOption{
			runtime.WithWorkDir(pluginDirs[key], dirs[key]),
			runtime.WithToken(pt),
			// 工作流 test 节点超时 600s；CI/冷缓存下 go build / go test ./... 可能超过 2 分钟，
			// 工具调用预算与节点上限对齐为 10 分钟。UI/CLI/MCP 各有更短的调用方 ctx 超时。
			runtime.WithTimeouts(0, 0, 10*time.Minute),
			runtime.WithEnv(
				"TRUSS_HOST_ADDR="+deps.HostAddr,
				"TRUSS_HOST_TOKEN="+pt,
				"TRUSS_PLUGIN_CONFIG="+string(cfg),
				"TRUSS_PROJECT_ROOT="+deps.ProjectRoot,
				"TRUSS_INSTANCE_ID="+deps.InstanceID,
			),
		}
		if m.Declared.Mode == manifest.ModePython {
			// CR-127：解释器解析（含自动下载）与 venv/pip 准备都移到 Open/Start（请求 ctx，最长 10 分钟）；
			// load 的 factory 只构造懒运行时，不做网络/磁盘重活。
			pyOpts := append([]runtime.ExecOption{}, opts...)
			return pythonenv.NewLazyRuntime(key, func(ctx context.Context) (runtime.Runtime, error) {
				py, perr := deps.PythonInterpreter(ctx)
				if perr != nil {
					return nil, perr
				}
				prepared, err := deps.PreparePythonRuntime(ctx, key, m, py)
				if err != nil {
					return nil, err
				}
				return runtime.NewPythonFromManifestWithInterpreter(m, prepared, pyOpts...)
			}), nil
		}
		if m.Declared.Mode == manifest.ModeWasm {
			return runtime.NewWasmFromManifest(m, runtime.WasmConfig{
				WorkDir: pluginDirs[key],
				Env: []string{
					"TRUSS_PLUGIN_CONFIG=" + string(cfg),
					"TRUSS_PLUGIN_NAME=" + m.Declared.Name,
					"TRUSS_PLUGIN_VERSION=" + m.Declared.Version,
					"TRUSS_PLUGIN_DATA=" + dirs[key],
					"TRUSS_PROJECT_ROOT=" + deps.ProjectRoot,
					"TRUSS_INSTANCE_ID=" + deps.InstanceID,
				},
				OpenFile: func(_ context.Context, path, mode string) (runtime.WasmFile, error) {
					f, err := deps.OpenFileForPlugin(key, path, mode)
					if err != nil {
						return nil, err
					}
					return f, nil
				},
				Audit: deps.Logf,
				Capability: func(ctx context.Context, capName string, args map[string]string) (any, error) {
					switch capName {
					case "permission.request":
						h := deps.HostNow()
						if h == nil {
							return nil, fmt.Errorf("能力网关未就绪")
						}
						ap, err := h.RequestApproval(key, args["capability"], args["reason"])
						if err != nil {
							return nil, err
						}
						return ap, nil
					case "plugin.call":
						input := json.RawMessage(strings.TrimSpace(args["input"]))
						if len(input) == 0 {
							input = json.RawMessage("null")
						}
						depth := runtime.CallDepth(ctx) + 1
						if depth < 1 {
							depth = 1
						}
						data, err := deps.CallPlugin(ctx, key, args["target"], args["tool"], depth, input)
						if err != nil {
							if deps.Logf != nil {
								deps.Logf("plugin.call.denied", map[string]any{"caller": key, "target": args["target"], "tool": args["tool"], "error": err.Error(), "via": "wasm"})
							}
							return nil, err
						}
						if deps.Logf != nil {
							deps.Logf("plugin.call", map[string]any{"caller": key, "target": args["target"], "tool": args["tool"], "depth": depth, "via": "wasm"})
						}
						return json.RawMessage(data), nil
					case "bus.subscribe":
						err := deps.BusSubscribe(ctx, key, args["topic"])
						if deps.Logf != nil {
							if err != nil {
								deps.Logf("bus.subscribe.denied", map[string]any{"caller": key, "topic": args["topic"], "error": err.Error(), "via": "wasm"})
							} else {
								deps.Logf("bus.subscribe", map[string]any{"caller": key, "topic": args["topic"], "via": "wasm"})
							}
						}
						return nil, err
					case "bus.publish":
						data := args["data"]
						if strings.TrimSpace(data) == "" {
							data = "null"
						}
						err := deps.BusPublish(ctx, key, args["topic"], json.RawMessage(data))
						if deps.Logf != nil {
							if err != nil {
								deps.Logf("bus.publish.denied", map[string]any{"caller": key, "topic": args["topic"], "error": err.Error(), "via": "wasm"})
							} else {
								deps.Logf("bus.publish", map[string]any{"caller": key, "topic": args["topic"], "via": "wasm"})
							}
						}
						return nil, err
					}
					return deps.ExecForPlugin(key, capName, args)
				},
			})
		}
		return runtime.NewExecFromManifest(m, opts...)
	}
}
