// 本文件（builtins.go）：framework 架构静态检查的宿主 builtin（arch-check）。
//
// 0116 §4.2：arch-check 与 `truss project check` 共用 twc/project.CheckArchitecture
// （ARCH-000/001/002 与 framework 的 MODE-002/003）；本包只做 workflow.Builtin 适配：
// 成功时返回结构化 JSON，失败时返回含规则 ID 与修复建议的可操作错误文本。
// 规则逻辑全部在 twc/project，不复制到 builtin 或 CLI；lead 把 Builtins() 合并进
// devbuiltins 的 Builtins 表，并在 framework default workflow 中保留 arch-check 节点。
//
// truss: v2.7.12-alpha

// Package archcheck 提供 framework 架构静态检查的 workflow builtin（arch-check）。
package archcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
)

// BuiltinName 是 workflow 节点引用的 builtin 名（0116 §4.2；MODE-003 检查 default workflow 含它）。
const BuiltinName = "arch-check"

// Builtins 返回本包拥有的宿主内置任务：arch-check 执行共享静态架构检查。
func Builtins() map[string]workflow.Builtin {
	return map[string]workflow.Builtin{BuiltinName: runArchCheck}
}

// Check 执行共享静态架构检查并返回结构化结果（ARCH-000/001/002 + framework 的 MODE-002/003）。
// projectRoot 是项目根（truss.project 的父目录）；供测试与其他服务复用。
func Check(projectRoot string) project.ArchitectureCheckResult {
	return project.CheckArchitecture(projectRoot, nil, nil)
}

// runArchCheck 是 arch-check builtin 本体：成功返回 ArchitectureCheckResult JSON；
// 存在 error 级违规时返回 FailureMessage（含规则 ID、文件/路径与修复步骤）。
func runArchCheck(_ context.Context, env workflow.Env) (json.RawMessage, error) {
	root := strings.TrimSpace(env.ProjectRoot)
	if root == "" {
		return nil, fmt.Errorf("arch-check 失败：workflow.Env.ProjectRoot 为空；修复：由宿主提供项目根目录（truss.project 的父目录）后重跑 truss run -workflow default .")
	}
	res := Check(root)
	out, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("arch-check: 序列化检查结果失败: %w", err)
	}
	if !res.OK {
		return nil, fmt.Errorf("%s", FailureMessage(res))
	}
	return out, nil
}

// FailureMessage 把静态架构检查结果拼成 builtin 失败时的错误文本：
// 列出出现的规则 ID 与每条 error 违规（含路径与修复建议），并提示重跑命令。
func FailureMessage(res project.ArchitectureCheckResult) string {
	seen := map[string]bool{}
	var rules []string
	var details []string
	for _, v := range res.Violations {
		if v.Severity != project.SeverityError {
			continue
		}
		if !seen[v.RuleID] {
			seen[v.RuleID] = true
			rules = append(rules, v.RuleID)
		}
		details = append(details, v.String())
	}
	if len(details) == 0 {
		return "arch-check 失败：检查结果含 error 级问题但未提供明细；修复：运行 truss project check . 查看并修复后重跑 truss run -workflow default ."
	}
	return fmt.Sprintf("arch-check 失败（规则: %s）: %s；修复：按上述每条违规的修复步骤处理后，重跑 truss project check . 与 truss run -workflow default .",
		strings.Join(rules, ", "), strings.Join(details, "；"))
}
