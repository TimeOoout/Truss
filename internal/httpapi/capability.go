package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/TimeOoout/truss/internal/capability"
)

// CapabilityDeps 是能力端点的依赖。
type CapabilityDeps struct {
	Host  *capability.Host
	Token string
	// Log 记录每一次能力调用。宿主必须能回答"谁在什么时候读了什么"。
	Log func(event string, fields map[string]any)
}

// capabilityRequest 是插件发来的能力请求。
type capabilityRequest struct {
	// Plugin 是插件名。令牌是全局的，所以这个名字目前只是"自述"，
	// 真正的身份绑定要等每个插件独立的令牌（M8 后续）。
	Plugin     string            `json:"plugin"`
	Capability string            `json:"capability"`
	Args       map[string]string `json:"args"`
}

// handleCapability 执行插件请求的能力。
func handleCapability(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Host == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "能力网关未接入"})
			return
		}
		// 令牌防止同机其它进程冒充插件调用宿主。
		if deps.Token != "" && r.Header.Get("X-Truss-Token") != deps.Token {
			deps.log("capability.denied", map[string]any{"reason": "bad-token", "cap": "?"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}

		var req capabilityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON"})
			return
		}

		data, err := deps.exec(req)
		if err != nil {
			deps.log("capability.denied", map[string]any{
				"plugin": req.Plugin, "cap": req.Capability, "error": err.Error(),
			})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		}

		deps.log("capability.call", map[string]any{
			"plugin": req.Plugin, "cap": req.Capability, "path": req.Args["path"],
		})
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}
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
