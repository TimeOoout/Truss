// 本文件（cr.go）：CR 记录门禁 builtin（cr / cr-fix）。
//
// 只检查最新一轮 CR 归档的 README.md / RESULT.md 存在；真正的 review 由独立会话完成。
//
// truss: v2.5.8-alpha

package recordsbuiltins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/workflow"
)

// latestCRDir 找 .codereview 下最新的轮次目录（YYYY-MM-DD*）。
func latestCRDir(root string) (string, string, error) {
	base := filepath.Join(root, ".codereview")
	ents, err := os.ReadDir(base)
	if err != nil {
		return "", "", fmt.Errorf("读取 .codereview 失败: %w", err)
	}
	best := ""
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), "20") && e.Name() != "bugs" && e.Name() > best {
			best = e.Name()
		}
	}
	if best == "" {
		return "", "", fmt.Errorf("没有 CR 目录")
	}
	return base, best, nil
}

// runCRRecord 是 M25 的 CR 记录门禁（不是质量门禁）：不调用 LLM，只要求最新一轮 CR 归档有 README.md（review 已由独立会话完成）。
func runCRRecord(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, id, err := latestCRDir(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	readme := filepath.Join(base, id, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("CR 节点：最新轮次 %s 缺少 README.md", id)
	}
	return json.Marshal(map[string]any{"crDir": filepath.Join(".codereview", id), "readme": readme, "bytes": len(raw)})
}

// runCRFixRecord 是 M25 的 CR-fix 记录门禁（不是质量门禁）：要求最新一轮有 RESULT.md（修复/验收记录），实际修复由单写入者会话完成。
func runCRFixRecord(ctx context.Context, env workflow.Env) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, id, err := latestCRDir(env.ProjectRoot)
	if err != nil {
		return nil, err
	}
	result := filepath.Join(base, id, "RESULT.md")
	raw, err := os.ReadFile(result)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("CR-fix 节点：最新轮次 %s 缺少 RESULT.md", id)
	}
	return json.Marshal(map[string]any{"crDir": filepath.Join(".codereview", id), "result": result, "bytes": len(raw)})
}
