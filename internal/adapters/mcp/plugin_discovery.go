// 本文件（plugin_discovery.go）：MCP 只读插件发现工具 plugin_list / plugin_describe（016）。
//
// 在线优先走宿主 admin API（GET /v1/plugins 与 /v1/plugins/describe），与 HTTP/CLI 共用
// 同一份 plugincatalog 发现模型和实时运行状态；宿主不可达/未配置 admin.token 时回退离线注册表
// （工具描述与 inputSchema 仍来自已安装 manifest，运行状态标记 unknown）。
//
// truss: v2.7.6-alpha

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/services/plugincatalog"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func (s *server) offlinePluginNote() string {
	return "宿主不可达或未配置 admin.token；运行状态未知（status.state=unknown），仅为离线注册表清单，工具 schema 来自已安装 manifest"
}

func (s *server) pluginListTool(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	live, hostErr := s.hostDo(ctx, http.MethodGet, "/v1/plugins", nil, "", false)
	if hostErr == nil {
		if m, ok := live.(map[string]any); ok {
			m["source"] = "host"
			return m, nil
		}
		return map[string]any{"plugins": live, "source": "host"}, nil
	}
	records, rerr := registry.ListReadOnly(s.cfg.DataDir)
	if rerr != nil {
		return nil, fmt.Errorf("读取插件失败：宿主不可达（%v）；离线注册表读取失败: %w", hostErr, rerr)
	}
	abs, _ := filepath.Abs(s.cfg.DataDir)
	return map[string]any{
		"plugins":   plugincatalog.PluginCatalogSummaries(records, nil),
		"source":    "offline",
		"dataDir":   abs,
		"hostError": hostErr.Error(),
		"note":      s.offlinePluginNote(),
	}, nil
}

func (s *server) pluginDescribeTool(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Plugin string `json:"plugin"`
		ID     string `json:"id"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	selector := strings.TrimSpace(args.Plugin)
	if selector == "" {
		selector = strings.TrimSpace(args.ID)
	}
	if selector == "" {
		return nil, fmt.Errorf("参数不合法: 需要 plugin（或 id）选择器：安装记录 id、publisher/name、name 或 name@version")
	}
	path := "/v1/plugins/describe?plugin=" + url.QueryEscape(selector)
	live, hostErr := s.hostDo(ctx, http.MethodGet, path, nil, "", false)
	if hostErr == nil {
		if m, ok := live.(map[string]any); ok {
			m["source"] = "host"
			return m, nil
		}
		return map[string]any{"plugin": live, "source": "host"}, nil
	}
	records, rerr := registry.ListReadOnly(s.cfg.DataDir)
	if rerr != nil {
		return nil, fmt.Errorf("读取插件失败：宿主不可达（%v）；离线注册表读取失败: %w", hostErr, rerr)
	}
	rec, _, rerr := plugincatalog.ResolvePluginRecord(records, selector)
	if rerr != nil {
		return nil, fmt.Errorf("%w；宿主查询也失败: %v", rerr, hostErr)
	}
	detail, derr := plugincatalog.PluginCatalogDetail(rec, nil)
	if derr != nil {
		return nil, derr
	}
	abs, _ := filepath.Abs(s.cfg.DataDir)
	return map[string]any{
		"plugin":    detail,
		"source":    "offline",
		"dataDir":   abs,
		"hostError": hostErr.Error(),
		"note":      s.offlinePluginNote(),
	}, nil
}
