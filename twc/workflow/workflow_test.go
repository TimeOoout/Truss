// 本文件（workflow_test.go）：工作流引擎测试。
//
// truss: v2.0.0-alpha

package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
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
	caller := &fakeCaller{inputs: map[string]json.RawMessage{}}
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "read", Plugin: "p/reader", Tool: "ReadNote"},
		{ID: "write", Plugin: "p/writer", Tool: "Append", After: []string{"read"},
			Inputs: map[string]json.RawMessage{"data": json.RawMessage(`"${read.output}"`), "name": json.RawMessage(`"literal"`)}},
		{ID: "check", Builtin: "noop", After: []string{"write"}},
	}}
	res, err := Run(context.Background(), dag, Options{
		WorkspaceRoot: wsRoot, RunID: "run-1", Caller: caller,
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
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if fi, err := os.Stat(filepath.Join(wsRoot, "runs", "workflows", "run-1", sub)); err != nil || !fi.IsDir() {
			t.Fatalf("运行目录缺 %s: %v", sub, err)
		}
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
	res, err := Run(context.Background(), dag, Options{Caller: caller})
	if err != nil {
		t.Fatalf("skip 失败不应中断整次运行: %v", err)
	}
	status := map[string]string{}
	for _, s := range res.Steps {
		status[s.ID] = s.Status
	}
	if status["bad"] != "skipped" || status["dep"] != "skipped" || status["free"] != "ok" {
		t.Fatalf("跳过传播不对: %+v", status)
	}
	if len(caller.calls) != 2 {
		t.Fatalf("dep 不应被调用: %v", caller.calls)
	}
}

func TestRunErrors(t *testing.T) {
	// abort 失败
	caller := &fakeCaller{inputs: map[string]json.RawMessage{}, fail: map[string]bool{"p/x.T": true}}
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T"},
	}}, Options{Caller: caller}); err == nil {
		t.Fatal("abort 失败应返回错误")
	}

	// 未知 builtin
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Builtin: "missing"},
	}}, Options{}); err == nil {
		t.Fatal("未注册 builtin 应报错")
	}

	// 未注册 Caller
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T"},
	}}, Options{}); err == nil {
		t.Fatal("没有 Caller 时应报错")
	}

	// 不存在的输出引用
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "x", Plugin: "p/x", Tool: "T", Inputs: map[string]json.RawMessage{"a": json.RawMessage(`"${nope.output}"`)}},
	}}, Options{Caller: &fakeCaller{inputs: map[string]json.RawMessage{}}}); err == nil {
		t.Fatal("引用不存在的输出应报错")
	}

	// 环检测（绕过 schema 校验直接构造）
	if _, err := Run(context.Background(), &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "a", Builtin: "b", After: []string{"b"}},
		{ID: "b", Builtin: "b", After: []string{"a"}},
	}}, Options{}); err == nil {
		t.Fatal("有环应报错")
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
	var gotInput string
	dag := &project.WorkflowDAG{SchemaVersion: project.SchemaVersion, Nodes: []project.WorkflowNode{
		{ID: "ask", Decision: &project.WorkflowDecision{Actor: "human", Prompt: "选一个", Options: []string{"A", "B"}}},
		{ID: "after", Builtin: "capture", After: []string{"ask"}, Inputs: map[string]json.RawMessage{"value": json.RawMessage(`"${ask.output}"`)}},
	}}
	_, err := Run(context.Background(), dag, Options{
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
	if gotInput != `{"answer":"A"}` {
		t.Fatalf("下游应拿到 decision 回答作为输出: %q", gotInput)
	}
}
