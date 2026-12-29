// 本文件（capability.go）：宿主能力端点，处理插件发来的 fs 读写请求。
//
// 身份从 X-Truss-Token 解析而不是相信请求体：否则插件可以冒充别人，按别人的能力策略调用。
//
// truss: v2.7.5-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

// CapabilityDeps 是能力端点的依赖。
// CapabilityHost 是能力网关的接口：*capability.Host 实现它，
// 应用层还可以用代理包一层，让每次请求都取"当前"宿主（CR-051）。
type CapabilityHost interface {
	Read(plugin, path string) ([]byte, error)
	Write(plugin, path string, data []byte) error
	Stat(plugin, path string) (os.FileInfo, error)
	List(plugin, path string) ([]os.DirEntry, error)
	OpenFile(plugin, path, mode string) (*capability.OpenedFile, error)
}

type CapabilityDeps struct {
	Host CapabilityHost
	// M35：按插件 token 路由到项目 run runtime 的 Host（nil 时退回 Host）。
	HostForToken func(token string) CapabilityHost
	// Approvals 是 M32 运行时权限申请/审批管理器（可选；nil 时相关端点 503）。
	Approvals *capability.ApprovalManager
	// Token 是管理员令牌（<data>/admin.token），供 install/uninstall/open/close/project-run/build 等管理端点使用；
	// 能力端点的身份来自插件令牌（Plugins/PluginsFn），不是这个字段。
	Token string
	// ApprovalToken 是宿主生成的人类审批通道凭据（<data>/approval.token）；
	// 携带 X-Truss-Approval-Token 的请求服务端派生 actor=human，否则为 agent（CR-234）。
	ApprovalToken string

	// Plugins 是「插件令牌 → 插件名」的映射。
	// 能力请求的身份由令牌解析，而不是相信请求体里的自述字段。
	Plugins map[string]string

	// PluginsFn 在非 nil 时替代 Plugins，用于运行期可变的令牌表。
	PluginsFn func() map[string]string

	// Insecure 关闭鉴权，只用于测试与本地调试。
	// 默认必须为 false：鉴权的默认值只能是"拒绝"。
	Insecure bool

	// Log 记录每一次能力调用。宿主必须能回答"谁在什么时候读了什么"。
	Log func(event string, fields map[string]any)

	// CallPlugin 是 plugin.call（插件→插件，经宿主代理）的执行钩子；为 nil 时端点返回 503。
	CallPlugin func(ctx context.Context, caller, target, tool string, depth int, input json.RawMessage) (json.RawMessage, error)

	// BusPublish / BusSubscribe 是 SDK 事件总线的执行钩子；为 nil 时对应端点返回 503。
	BusPublish   func(ctx context.Context, caller, topic string, data json.RawMessage) error
	BusSubscribe func(ctx context.Context, caller, topic string) error

	// M34 多项目：按项目路径准备项目级 approval manager；nil 时只沿用 legacy deps.Approvals。
	EnsureProjectApprovals func(dir string) (*capability.ApprovalManager, error)
	// ProjectTokenDir 把项目 token 映射到项目根目录；nil 表示不启用项目 token。
	ProjectTokenDir func(token string) (string, bool)
	// AuthorizeProjectRun 判断 token 是否能运行 dir 对应的项目（非 admin 的项目 token 路径）。
	AuthorizeProjectRun func(token, dir string) bool
	AuthorizeRunProject func(token, id string) bool
	// EnsureProjectToken 是宿主级（admin）为项目签发/重建 project token 的动作（0082 route B）。
	EnsureProjectToken func(dir string) (map[string]any, error)
	// ListProjects 返回已注册项目列表（磁盘注册 + 宿主内存 runtime/active 状态，018）；nil → 503。
	ListProjects func() (any, error)
	// UnregisterProject 注销项目注册（只删注册文件，不删项目源码/工作区；018）；nil → 503。
	UnregisterProject func(ctx context.Context, id string) (any, error)
	// M35/CR-240：项目 token 的只读 runs 过滤。
	ListRunsForProject func(dir string) (any, error)
	GetRunForProject   func(dir, id string) (any, error)
	// M35：按插件 token 路由到项目独立 runtime 的 plugin.call / bus 回调。
	CallPluginForToken   func(ctx context.Context, token, caller, target, tool string, depth int, input json.RawMessage) (json.RawMessage, error)
	BusPublishForToken   func(ctx context.Context, token, caller, topic string, data json.RawMessage) error
	BusSubscribeForToken func(ctx context.Context, token, caller, topic string) error
}

// capabilityRequest 是插件发来的能力请求。
type capabilityRequest struct {
	// Plugin 为兼容旧 SDK 保留；真正的身份以 X-Truss-Token 在 PluginsFn 中解析出的插件名为准，
	// 请求体里的这个值只会在未解析出身份时原样使用（Insecure 测试路径）。
	Plugin     string            `json:"plugin"`
	Capability string            `json:"capability"`
	Args       map[string]string `json:"args"`
}

// handleCapability 执行插件请求的能力。
func handleCapability(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 每个请求使用独立拷贝：routed Host 不能写回闭包共享的 deps（CR-230）。
		d := deps
		if d.Host == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "能力网关未接入"})
			return
		}
		// 身份由令牌解析：请求体里的 plugin 字段不可信（CR-027）。
		// 未配置插件令牌时默认拒绝，而不是相信自述身份（CR-046）。
		plugins := d.Plugins
		if d.PluginsFn != nil {
			plugins = d.PluginsFn()
		}
		token := r.Header.Get("X-Truss-Token")
		plugin, ok := plugins[token]
		if !d.Insecure && (!ok || len(plugins) == 0) {
			d.log("capability.denied", map[string]any{"reason": "no-identity"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		// token 身份与路由 Host 必须在读 body 前解析；刷新后的旧 token 不允许回退主 Host。
		if d.HostForToken != nil {
			h := d.HostForToken(token)
			if h == nil {
				d.log("capability.denied", map[string]any{"reason": "token-expired"})
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌已失效"})
				return
			}
			d.Host = h
		}

		// 能力请求很小（路径 + 最多几十字节内容以外）：1 MiB 足够，
		// 复用安装包的 64 MiB 等于给能力端点放了个大口子（CR-086）。
		body := http.MaxBytesReader(w, r.Body, 128<<20) /* JSON 转义最坏 6×，16MiB 合法写入留足空间（CR-205） */
		var req capabilityRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON"})
			return
		}
		// 用令牌解析出的身份覆盖自述字段。
		if plugin != "" {
			req.Plugin = plugin
		}
		data, err := d.exec(req)
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, capability.ErrDenied) {
				status = http.StatusForbidden
			}
			if status == http.StatusForbidden {
				d.log("capability.denied", map[string]any{"plugin": req.Plugin, "cap": req.Capability, "error": err.Error()})
			} else {
				d.log("capability.error", map[string]any{"plugin": req.Plugin, "cap": req.Capability, "error": err.Error()})
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}

		d.log("capability.call", map[string]any{
			"plugin": req.Plugin, "cap": req.Capability, "path": req.Args["path"],
		})
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}
}

// ExecForPlugin 是宿主内部（wasm stdio 桥）调用能力的入口：调用方身份由宿主运行时从插件清单解析后传入，
// 不需要 X-Truss-Token；策略、白名单、审计与 HTTP 能力端点走同一个 exec。
func (d CapabilityDeps) ExecForPlugin(caller, capability string, args map[string]string) (any, error) {
	if d.Host == nil {
		return nil, errors.New("能力网关未接入")
	}
	req := capabilityRequest{Plugin: caller, Capability: capability, Args: args}
	data, err := d.exec(req)
	if err != nil {
		d.log("capability.denied", map[string]any{"plugin": caller, "cap": capability, "error": err.Error()})
		return nil, err
	}
	d.log("capability.call", map[string]any{"plugin": caller, "cap": capability, "path": args["path"]})
	return data, nil
}

// OpenFileForPlugin 是 wasm 句柄式 fs.open 的宿主入口：仍复用 capability.Host 的路径/逻辑根/
// 白名单校验，并记录与 HTTP 能力端点同形的审计事件。返回的 OpenedFile 由 wasm 实例句柄表持有。
func (d CapabilityDeps) OpenFileForPlugin(caller, path, mode string) (*capability.OpenedFile, error) {
	if d.Host == nil {
		return nil, errors.New("能力网关未接入")
	}
	f, err := d.Host.OpenFile(caller, path, mode)
	if err != nil {
		d.log("capability.denied", map[string]any{
			"plugin": caller, "cap": "fs.open", "path": path, "error": err.Error(),
		})
		return nil, err
	}
	d.log("capability.call", map[string]any{
		"plugin": caller, "cap": "fs.open", "path": path, "mode": mode,
	})
	return f, nil
}

// exec 分发能力名到具体操作。
func (d CapabilityDeps) exec(req capabilityRequest) (any, error) {
	path := req.Args["path"]
	switch capability.Name(req.Capability) {
	case capability.Read:
		b, err := d.Host.Read(req.Plugin, path)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	case capability.Write:
		return nil, d.Host.Write(req.Plugin, path, []byte(req.Args["data"]))
	case capability.Stat:
		info, err := d.Host.Stat(req.Plugin, path)
		if err != nil {
			return nil, err
		}
		return map[string]any{"size": info.Size(), "isDir": info.IsDir()}, nil
	case capability.List:
		entries, err := d.Host.List(req.Plugin, path)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names, nil
	default:
		return nil, capability.ErrDenied
	}
}

// log 安全地写日志：deps.Log 可能为 nil（测试场景）。
func (d CapabilityDeps) log(event string, fields map[string]any) {
	if d.Log != nil {
		d.Log(event, fields)
	}
}
