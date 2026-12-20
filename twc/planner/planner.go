// Package planner 定义 TWC 规划/合成层（可替换）的插件工具契约（M22 之后接宿主适配）。
//
// 边界：TWC L1 内核（twc/project / twc/workspace）负责规则与校验，在宿主侧执行；
// 规划器是 SDK 插件（exec / wasm / py 任一模式），只产出候选 JSON，不直接写项目。
// 该包只有类型与接口，不绑定任何具体实现，也不 import 任何运行时代码。
//
// 本文件（planner.go）：Request / Response / Candidate 契约与 Planner 接口。
//
// truss: v2.0.0-alpha
package planner

import (
	"context"
	"encoding/json"
)

// ToolName 是 TWC planner 插件暴露的工具名（输入 Request JSON，输出 Response JSON）。
const ToolName = "TwcPlan"

// Limits 是一次规划/重试的预算。
type Limits struct {
	MaxAttempts int `json:"maxAttempts,omitempty"`
	MaxDepth    int `json:"maxDepth,omitempty"`
	Budget      int `json:"budget,omitempty"`
}

// PluginSummary 是宿主提供给 planner 的只读插件摘要（不包含插件私有数据）。
type PluginSummary struct {
	ID          string   `json:"id"`
	Version     string   `json:"version"`
	Description string   `json:"description,omitempty"`
	Tools       []string `json:"tools,omitempty"`
}

// Request 是宿主发给 planner 的请求。
type Request struct {
	Intent     string            `json:"intent"`
	Workflow   string            `json:"workflow,omitempty"` // 目标 workflow id；空时宿主按唯一 workflow 解析
	Workspace  json.RawMessage   `json:"workspace,omitempty"`
	Plugins    []PluginSummary   `json:"plugins,omitempty"`
	Templates  json.RawMessage   `json:"templates,omitempty"`
	Limits     Limits            `json:"limits,omitempty"`
	Violations []json.RawMessage `json:"violations,omitempty"`
}

// Candidate 是 planner 产出的候选 TWC 文件内容（原始 JSON；宿主用 twc/project 校验）。
type Candidate struct {
	Project    json.RawMessage   `json:"project"`
	Workflow   json.RawMessage   `json:"workflow"`
	WorkflowID string            `json:"workflowId,omitempty"` // 写回目标 workflow id；空时由 Request/唯一 workflow 决定
	GapPlugins []json.RawMessage `json:"gapPlugins,omitempty"`
}

// Response 是 planner 的输出。
type Response struct {
	Candidate Candidate `json:"candidate"`
	Decisions []string  `json:"decisions,omitempty"`
	Notes     string    `json:"notes,omitempty"`
}

// Planner 是宿主侧调用规划器的抽象；插件适配器（exec/wasm/py）实现它或通过 scheduler.Call 调用 TwcPlan。
type Planner interface {
	Plan(ctx context.Context, req Request) (Response, error)
}
