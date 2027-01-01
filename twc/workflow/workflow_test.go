// 本文件（workflow_test.go）：工作流引擎测试。
//
// truss: v2.7.10-alpha

package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

type fakeCaller struct {
	calls  []string
	inputs map[string]json.RawMessage
	fail   map[string]bool
}

func (f *fakeCaller) Call(_ context.Context, plugin, tool string, input json.RawMessage) (json.RawMessage, error) {
	f.calls = append(f.calls, plugin+"."+tool)
	f.inputs[plugin+"."+tool] = input
	if f.fail[plugin+"."+tool] {
		return nil, errors.New("boom")
	}
	return json.RawMessage(`{"ok":"` + tool + `"}`), nil
}

func TestRunOrderInputsAndRunDir(t *testing.T) {
	wsRoot := t.TempDir()
	runDir, err := workspace.NewRunDir(wsRoot, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	caller := &fakeCaller{inputs: map[string]json.RawMessage{}}
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "read", Plugin: "p/reader", Tool: "ReadNote"},
		{ID: "write", Plugin: "p/writer", Tool: "Append", After: []string{"read"},
			Inputs: map[string]json.RawMessage{"data": json.RawMessage(`"${read.output}"`), "name": json.RawMessage(`"literal"`)}},
		{ID: "check", Builtin: "noop", After: []string{"write"}},
	}}
	res, err := Run(context.Background(), dag, Options{
		RunDir: runDir, RunID: "run-1", Caller: caller,
		Builtins: map[string]Builtin{"noop": func(context.Context, Env) (json.RawMessage, error) {
			return json.RawMessage(`{"checked":true}`), nil
		}},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Steps) != 3 || res.Steps[0].ID != "read" || res.Steps[1].ID != "write" || res.Steps[2].ID != "check" {
		t.Fatalf("拓扑顺序不对: %+v", res.Steps)
	}
	if len(caller.calls) != 2 || caller.calls[0] != "p/reader.ReadNote" || caller.calls[1] != "p/writer.Append" {
		t.Fatalf("调用顺序不对: %v", caller.calls)
	}
	var in map[string]any
	_ = json.Unmarshal(caller.inputs["p/writer.Append"], &in)
	if in["name"] != "literal" {
		t.Fatalf("字面量输入错误: %v", in["name"])
	}
	// 上游输出是 {"ok":"ReadNote"}，作为整体对象放进 data
	raw, _ := json.Marshal(in["data"])
	if string(raw) != `{"ok":"ReadNote"}` {
		t.Fatalf("${read.output} 应替换为上游输出对象，实际 %s", raw)
	}
	if res.RunDir != runDir {
		t.Fatalf("Result.RunDir=%q want %q", res.RunDir, runDir)
	}
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if fi, err := os.Stat(filepath.Join(runDir, sub)); err != nil || !fi.IsDir() {
			t.Fatalf("运行目录缺 %s: %v", sub, err)
		}
	}
}

func TestRunStopsBeforeNextNodeWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "first", Builtin: "cancel"},
		{ID: "second", Builtin: "after", After: []string{"first"}},
	}}
	secondCalled := false
	_, err := Run(ctx, dag, Options{
		RunDir: t.TempDir(),
		Builtins: map[string]Builtin{
			"cancel": func(context.Context, Env) (json.RawMessage, error) {
				cancel()
				return json.RawMessage(`{"ok":true}`), nil
			},
			"after": func(context.Context, Env) (json.RawMessage, error) {
				secondCalled = true
				return json.RawMessage(`{}`), nil
			},
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled workflow should return context.Canceled, got %v", err)
	}
	if secondCalled {
		t.Fatal("workflow must not start the next node after cancellation")
	}
}

func TestWorkflowRunWritesRunFilesWithExplicitRunDir(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run-files")
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "echo", Builtin: "echo"},
	}}
	gotEnvDir := ""
	res, err := Run(context.Background(), dag, Options{
		RunDir: runDir, RunID: "run-files",
		Builtins: map[string]Builtin{"echo": func(_ context.Context, env Env) (json.RawMessage, error) {
			gotEnvDir = env.RunDir
			return json.RawMessage(`{"ok":true}`), nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.RunDir != runDir {
		t.Fatalf("Result.RunDir=%q want %q", res.RunDir, runDir)
	}
	if gotEnvDir != runDir {
		t.Fatalf("Env.RunDir=%q want %q", gotEnvDir, runDir)
	}
	in, err := os.ReadFile(filepath.Join(runDir, "input", "echo.json"))
	if err != nil || string(in) != "{}" {
		t.Fatalf("input file = %q err=%v", in, err)
	}
	out, err := os.ReadFile(filepath.Join(runDir, "output", "echo.json"))
	if err != nil || string(out) != `{"ok":true}` {
		t.Fatalf("output file = %q err=%v", out, err)
	}
}

func TestRunSkipFailureAndDependent(t *testing.T) {
	caller := &fakeCaller{inputs: map[string]json.RawMessage{},
		fail: map[string]bool{"p/bad.Tool": true}}
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "bad", Plugin: "p/bad", Tool: "Tool", OnFailure: "skip"},
		{ID: "dep", Plugin: "p/dep", Tool: "Tool", After: []string{"bad"}},
		{ID: "free", Plugin: "p/free", Tool: "Tool"},
	}}
	res, err := Run(context.Background(), dag, Options{RunDir: t.TempDir(), Caller: caller})
	if err != nil {
		t.Fatalf("skip 失败不应中断整次运行: %v", err)
	}
	status := map[string]string{}
	for _, s := range res.Steps {
		status[s.ID] = s.Status
	}
	if status["bad"] != "failed" || status["dep"] != "skipped" || status["free"] != "ok" {
		t.Fatalf("失败/跳过传播不对: %+v", status)
	}
	if !res.HasFailedStep() {
		t.Fatalf("onFailure=skip 的失败节点应保留 failed 供宿主判定 partial: %+v", res.Steps)
	}
	var badStep StepResult
	for _, s := range res.Steps {
		if s.ID == "bad" {
			badStep = s
		}
	}
	if badStep.Status != "failed" || badStep.Error == "" {
		t.Fatalf("失败节点应保留 failed 状态与 Error: %+v", badStep)
	}
	if len(caller.calls) != 2 {
		t.Fatalf("dep 不应被调用: %v", caller.calls)
	}
}

func TestRunHasFailedStepFalseForCleanRun(t *testing.T) {
	caller := &fakeCaller{inputs: map[string]json.RawMessage{}}
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "ok", Plugin: "p/ok", Tool: "Tool"},
	}}
	res, err := Run(context.Background(), dag, Options{RunDir: t.TempDir(), Caller: caller})
	if err != nil {
		t.Fatal(err)
	}
	if res.HasFailedStep() {
		t.Fatalf("clean run must not report failed steps: %+v", res.Steps)
	}
}

func TestRunErrors(t *testing.T) {
	runDir := t.TempDir()
	// abort 失败
	caller := &fakeCaller{inputs: map[string]json.RawMessage{}, fail: map[string]bool{"p/x.T": true}}
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T"},
	}}, Options{RunDir: runDir, Caller: caller}); err == nil {
		t.Fatal("abort 失败应返回错误")
	}

	// 未知 builtin
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Builtin: "missing"},
	}}, Options{RunDir: runDir}); err == nil {
		t.Fatal("未注册 builtin 应报错")
	}

	// 未注册 Caller
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T"},
	}}, Options{RunDir: runDir}); err == nil {
		t.Fatal("没有 Caller 时应报错")
	}

	// 不存在的输出引用
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T", Inputs: map[string]json.RawMessage{"a": json.RawMessage(`"${nope.output}"`)}},
	}}, Options{RunDir: runDir, Caller: &fakeCaller{inputs: map[string]json.RawMessage{}}}); err == nil {
		t.Fatal("引用不存在的输出应报错")
	}

	// 环检测（绕过 schema 校验直接构造）
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "a", Builtin: "b", After: []string{"b"}},
		{ID: "b", Builtin: "b", After: []string{"a"}},
	}}, Options{RunDir: runDir}); err == nil {
		t.Fatal("有环应报错")
	}

	// RunDir 为空必须显式失败，不再静默跳过落盘
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Builtin: "missing"},
	}}, Options{}); err == nil || !strings.Contains(err.Error(), "RunDir") {
		t.Fatalf("empty RunDir should fail explicitly, got %v", err)
	}
}

type fakeInteractor struct {
	got DecisionRequest
}

func (f *fakeInteractor) Ask(_ context.Context, req DecisionRequest) (json.RawMessage, error) {
	f.got = req
	return json.RawMessage(`{"answer":"A"}`), nil
}

func TestDecisionNodePausesAndFeedsOutput(t *testing.T) {
	interactor := &fakeInteractor{}
	runDir := t.TempDir()
	var gotInput string
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "ask", Decision: &project.WorkflowDecision{Actor: "human", Prompt: "选一个", Options: []string{"A", "B"}}},
		{ID: "after", Builtin: "capture", After: []string{"ask"}, Inputs: map[string]json.RawMessage{"value": json.RawMessage(`"${ask.output}"`)}},
	}}
	_, err := Run(context.Background(), dag, Options{
		RunDir:     runDir,
		Interactor: interactor,
		Builtins: map[string]Builtin{"capture": func(_ context.Context, env Env) (json.RawMessage, error) {
			gotInput = string(env.Steps[0].Output)
			return json.RawMessage(`{"ok":true}`), nil
		}},
	})
	if err != nil {
		t.Fatalf("decision workflow failed: %v", err)
	}
	if interactor.got.NodeID != "ask" || interactor.got.Actor != "human" || len(interactor.got.Options) != 2 {
		t.Fatalf("decision request 不对: %+v", interactor.got)
	}
	if interactor.got.RunDir != runDir {
		t.Fatalf("DecisionRequest.RunDir=%q want %q", interactor.got.RunDir, runDir)
	}
	if gotInput != `{"answer":"A"}` {
		t.Fatalf("下游应拿到 decision 回答作为输出: %q", gotInput)
	}
}
