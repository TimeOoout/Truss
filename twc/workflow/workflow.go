// 本文件（workflow.go）：项目 WorkflowDAG 的确定性执行引擎（M21 第一片）。
//
// 职责：按 after 依赖的拓扑顺序执行节点；插件节点通过 Caller 调工具（由上层接入运行时），
// 内置节点通过 Builtins 钩子执行；输入可用 ${<node>.output} 引用上游输出。
// 在全局：M21 的“项目与工作流”执行核心；当前提供引擎与运行目录，宿主 HTTP/CLI 接入在后续切片。
//
// 技术路线：单机确定性顺序执行（同层节点暂串行）；onFailure=skip 时失败节点保留 failed 状态与 Error，
// 只连带跳过依赖它的节点；宿主据 HasFailedStep 把顶层 run 标为 partial（CR-387）；
// 每节点可设 timeoutSeconds；结果含每步状态与输出，供事件 / round handoff 使用。
//
// truss: v2.7.10-alpha

package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

// Caller 调用一个已运行插件的工具。plugin 是 project.json 里的插件 id（publisher/name）。
type Caller interface {
	Call(ctx context.Context, plugin, tool string, input json.RawMessage) (json.RawMessage, error)
}

// DecisionRequest 是 decision 节点发给回答者（agent/human）的问题。
type DecisionRequest struct {
	NodeID  string   `json:"nodeId"`
	Actor   string   `json:"actor"`
	Prompt  string   `json:"prompt"`
	Options []string `json:"options,omitempty"`
	RunID   string   `json:"runId,omitempty"`
	RunDir  string   `json:"runDir,omitempty"`
}

// Interactor 负责暂停 workflow、向 agent/human 提问并等待回答；回答的 JSON 成为节点输出。
type Interactor interface {
	Ask(ctx context.Context, req DecisionRequest) (json.RawMessage, error)
}

// Builtin 是宿主内置任务；Env 提供项目根、工作区根与本次运行目录。
type Builtin func(ctx context.Context, env Env) (json.RawMessage, error)

// Env 是内置任务可用的路径上下文。
type Env struct {
	ProjectRoot string
	DataDir     string
	RunDir      string
	RunID       string
	Inputs      map[string]json.RawMessage
	Steps       []StepResult // 已完成节点结果（供 consolidate 等汇总型 builtin）
}

// Options 是一次运行的参数。
type Options struct {
	ProjectRoot string
	RunDir      string // 本次运行的持久化目录（宿主显式提供；空值报错，不再隐式创建）
	DataDir     string // 宿主 dataDir；records-validate 校验 journal 用（空则跳过 journal）
	RunID       string // 空则自动生成
	Caller      Caller
	Interactor  Interactor // decision 节点用；nil 时遇到 decision 节点会失败
	Builtins    map[string]Builtin
	Inputs      map[string]json.RawMessage
}

// StepResult 是单个节点的执行结果。
type StepResult struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"` // ok / skipped / failed（onFailure=skip 的失败节点保持 failed）
	Output     json.RawMessage `json:"output,omitempty"`
	Error      string          `json:"error,omitempty"`
	DurationMS int64           `json:"durationMs,omitempty"`
}

// Result 是一次工作流运行的结果。
type Result struct {
	RunID  string       `json:"runId"`
	RunDir string       `json:"runDir,omitempty"`
	Steps  []StepResult `json:"steps"`
}

// Run 执行工作流 DAG。返回 error 表示中断（abort）；onFailure=skip 的失败记录在 Steps 中。
func Run(ctx context.Context, dag *project.WorkflowDAG, opts Options) (Result, error) {
	res := Result{}
	if dag == nil {
		return res, fmt.Errorf("workflow: DAG 为空")
	}
	res.RunID = opts.RunID
	if res.RunID == "" {
		res.RunID = workspace.NewRunID()
	}
	if strings.TrimSpace(opts.RunDir) == "" {
		return res, fmt.Errorf("workflow: Options.RunDir 为空（必须提供运行目录）")
	}
	res.RunDir = opts.RunDir

	order, err := topoOrder(dag)
	if err != nil {
		return res, err
	}

	status := map[string]string{}
	outputs := map[string]json.RawMessage{}
	inputs, err := PrepareInputs(dag, opts.Inputs)
	if err != nil {
		return res, err
	}
	env := Env{ProjectRoot: opts.ProjectRoot, DataDir: opts.DataDir, RunDir: res.RunDir, RunID: res.RunID, Inputs: inputs}

	for _, n := range order {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		// 依赖被跳过 → 本节点也跳过（避免用缺失的输出调用下游）。
		skip := false
		for _, dep := range n.After {
			if status[dep] == "skipped" || status[dep] == "failed" {
				skip = true
			}
		}
		if skip {
			status[n.ID] = "skipped"
			res.Steps = append(res.Steps, StepResult{ID: n.ID, Status: "skipped", Error: "依赖节点被跳过/失败"})
			continue
		}

		start := time.Now()
		stepCtx := ctx
		cancel := func() {}
		if !(n.Decision != nil && n.TimeoutSeconds == 0) {
			timeout := time.Duration(n.TimeoutSeconds) * time.Second
			if timeout <= 0 {
				timeout = 10 * time.Minute
			} // 默认上限，防节点无 timeout 永久占住请求
			stepCtx, cancel = context.WithTimeout(ctx, timeout)
		}

		var out json.RawMessage
		var stepErr error
		env.Steps = res.Steps
		in, inputErr := buildInput(n, outputs, env.ProjectRoot, inputs)
		if inputErr != nil {
			stepErr = inputErr
		} else {
			if werr := writeRunFile(res.RunDir, "input", n.ID, in); werr != nil {
				stepErr = werr
			}
		}
		if stepErr == nil {
			if n.Decision != nil {
				if opts.Interactor == nil {
					stepErr = fmt.Errorf("decision 节点 %s 需要交互回调（Interactor 为空）", n.ID)
				} else {
					out, stepErr = opts.Interactor.Ask(stepCtx, DecisionRequest{
						NodeID: n.ID, Actor: n.Decision.Actor, Prompt: n.Decision.Prompt,
						Options: n.Decision.Options, RunID: res.RunID, RunDir: res.RunDir,
					})
				}
			} else if n.Builtin != "" {
				fn, ok := opts.Builtins[n.Builtin]
				if !ok {
					stepErr = fmt.Errorf("builtin 任务未注册: %q", n.Builtin)
				} else {
					out, stepErr = fn(stepCtx, env)
				}
			} else if opts.Caller == nil {
				stepErr = fmt.Errorf("插件调用未接入（Caller 为空）")
			} else {
				out, stepErr = opts.Caller.Call(stepCtx, n.Plugin, n.Tool, in)
			}
		}
		cancel()
		step := StepResult{ID: n.ID, DurationMS: time.Since(start).Milliseconds()}
		if stepErr != nil {
			step.Status = "failed"
			step.Error = stepErr.Error()
			if n.OnFailure == "skip" {
				// CR-387：失败节点保留 failed 状态与 Error；依赖它的节点因依赖 failed 而 skipped。
				// 宿主据此把顶层 run 标为 partial（succeeded_with_skips），journal 记录 failed check。
				status[n.ID] = "failed"
				res.Steps = append(res.Steps, step)
				continue
			}
			status[n.ID] = "failed"
			res.Steps = append(res.Steps, step)
			return res, fmt.Errorf("workflow: 节点 %s 失败: %w", n.ID, stepErr)
		}
		if len(out) == 0 {
			out = json.RawMessage("null")
		}
		if werr := writeRunFile(res.RunDir, "output", n.ID, out); werr != nil {
			step.Status = "failed"
			step.Error = werr.Error()
			res.Steps = append(res.Steps, step)
			return res, fmt.Errorf("workflow: 写节点 %s 输出失败: %w", n.ID, werr)
		}
		status[n.ID] = "ok"
		outputs[n.ID] = out
		step.Status = "ok"
		step.Output = out
		res.Steps = append(res.Steps, step)
	}
	return res, nil
}

// HasFailedStep reports whether any node ended failed. Run returns a nil error for
// onFailure=skip failures, so callers use this to tell a partial run from a clean success.
func (r Result) HasFailedStep() bool {
	for _, s := range r.Steps {
		if s.Status == "failed" {
			return true
		}
	}
	return false
}

// buildInput 把节点的 inputs 映射组装成 JSON 对象；值形如 ${id.output} 的整段替换为上游输出，
// ${project.root} 替换为本次 run 的项目根（宿主路径，供页面等工具按项目定位）。
func buildInput(n project.WorkflowNode, outputs map[string]json.RawMessage, projectRoot string, inputs map[string]json.RawMessage) (json.RawMessage, error) {
	if len(n.Inputs) == 0 {
		return json.RawMessage("{}"), nil
	}
	m := make(map[string]json.RawMessage, len(n.Inputs))
	for k, raw := range n.Inputs {
		var v string
		if json.Unmarshal(raw, &v) != nil || !strings.HasPrefix(v, "${") || !strings.HasSuffix(v, "}") {
			m[k] = raw
			continue
		}
		if v == "${project.root}" {
			b, err := json.Marshal(projectRoot)
			if err != nil {
				return nil, err
			}
			m[k] = b
			continue
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(v, "${"), "}")
		if strings.HasPrefix(inner, "inputs.") {
			name := strings.TrimPrefix(inner, "inputs.")
			in, ok := inputs[name]
			if !ok {
				return nil, fmt.Errorf("输入 %q 缺少 workflow input %q", k, name)
			}
			m[k] = in
			continue
		}
		if !strings.HasSuffix(inner, ".output") {
			return nil, fmt.Errorf("输入 %q 的绑定 %q 暂不支持（只支持 ${inputs.name}/${<node>.output}/${project.root}）", k, v)
		}
		id := strings.TrimSuffix(inner, ".output")
		out, ok := outputs[id]
		if !ok {
			return nil, fmt.Errorf("输入 %q 引用了不存在的输出: %q", k, v)
		}
		m[k] = out
	}
	return json.Marshal(m)
}

// topoOrder 返回确定性的拓扑顺序（同一层按原清单顺序）；检测到环时报错。
func topoOrder(dag *project.WorkflowDAG) ([]project.WorkflowNode, error) {
	idx := make(map[string]int, len(dag.Nodes))
	for i, n := range dag.Nodes {
		idx[n.ID] = i
	}
	indeg := make([]int, len(dag.Nodes))
	adj := make([][]int, len(dag.Nodes))
	for i, n := range dag.Nodes {
		for _, dep := range n.After {
			j, ok := idx[dep]
			if !ok {
				return nil, fmt.Errorf("workflow: after 引用了未知节点 %q", dep)
			}
			adj[j] = append(adj[j], i)
			indeg[i]++
		}
	}
	out := make([]project.WorkflowNode, 0, len(dag.Nodes))
	done := make([]bool, len(dag.Nodes))
	for len(out) < len(dag.Nodes) {
		picked := -1
		for i := range dag.Nodes {
			if !done[i] && indeg[i] == 0 {
				picked = i
				break
			}
		}
		if picked < 0 {
			return nil, fmt.Errorf("workflow: DAG 存在环")
		}
		done[picked] = true
		out = append(out, dag.Nodes[picked])
		for _, j := range adj[picked] {
			indeg[j]--
		}
	}
	return out, nil
}

// writeRunFile 把节点输入/输出写入 runs/workflows/<run-id>/{input,output}/<node>.json。
func writeRunFile(runDir, kind, nodeID string, raw []byte) error {
	name := strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(nodeID)
	if name == "" {
		name = "node"
	}
	dir := filepath.Join(runDir, kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o644)
}
