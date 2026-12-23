// 本文件（goal_tools.go）：0084 Goal MCP 只读工具适配（Host API 客户端）。
//
// truss: v2.5.7-alpha
package mcp

import (
	"context"
	"fmt"
)

func (s *server) goalReadTool(ctx context.Context, action string, raw []byte) (any, error) {
	var args struct {
		Dir string `json:"dir"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return nil, fmt.Errorf("参数不合法: %w", err)
	}
	dir, err := resolveMCPProjectDir(args.Dir)
	if err != nil {
		return nil, err
	}
	body, _ := writeJSONBody(map[string]any{"dir": dir})
	return s.hostDo(ctx, "POST", "/v1/project/goal/"+action, body, "application/json", false, dir)
}
