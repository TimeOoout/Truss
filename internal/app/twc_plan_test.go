// 本文件（twc_plan_test.go）：TWC planner 宿主适配与 L1 校验反馈循环的测试。
//
// truss: v2.0.0-alpha
package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

type plannerRuntime struct {
	responses []json.RawMessage
	requests  []planner.Request
}

func (p *plannerRuntime) Start(context.Context) error  { return nil }
func (p *plannerRuntime) Health(context.Context) error { return nil }
func (p *plannerRuntime) Stop(context.Context) error   { return nil }
func (p *plannerRuntime) Call(_ context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	if method != planner.ToolName {
		return nil, nil
	}
	var req planner.Request
	_ = json.Unmarshal(in, &req)
	p.requests = append(p.requests, req)
	i := len(p.requests) - 1
	if i >= len(p.responses) {
		i = len(p.responses) - 1
	}
	return p.responses[i], nil
}

func plannerStack(t *testing.T, rt runtime.Runtime) *stack {
	t.Helper()
	reg, err := registry.Open(filepath.Join(t.TempDir(), ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "planner", Version: "1.0.0", Publisher: "github.com/timeooout", Mode: manifest.ModeExec,
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil }
	if err := st.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func plannerResponse(t *testing.T, project, workflow string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(planner.Response{Candidate: planner.Candidate{
		Project: json.RawMessage(project), Workflow: json.RawMessage(workflow),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPlanTWCRetriesWithFeedback(t *testing.T) {
	rt := &plannerRuntime{responses: []json.RawMessage{
		plannerResponse(t, `{"schemaVersion":"bad"}`, `{}`),
		plannerResponse(t, `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`,
			`{"schemaVersion":"twc/v1","nodes":[{"id":"c","builtin":"project-check"}]}`),
	}}
	st := plannerStack(t, rt)
	resp, vs, err := st.planTWC(context.Background(), "planner", planner.Request{Intent: "新建项目", Limits: planner.Limits{MaxAttempts: 2}})
	if err != nil {
		t.Fatalf("重试后应通过: %v (%v)", err, vs)
	}
	if len(rt.requests) != 2 || len(rt.requests[0].Violations) != 0 || len(rt.requests[1].Violations) == 0 {
		t.Fatalf("第一次失败后应把 violations 反馈给第二次请求: %+v", rt.requests)
	}
	if len(resp.Candidate.Project) == 0 {
		t.Fatal("应返回 planner 的候选")
	}
}

func TestPlanTWCExhaustsAttempts(t *testing.T) {
	rt := &plannerRuntime{responses: []json.RawMessage{
		plannerResponse(t, `{"schemaVersion":"bad"}`, `{}`),
	}}
	st := plannerStack(t, rt)
	_, vs, err := st.planTWC(context.Background(), "planner", planner.Request{Intent: "x", Limits: planner.Limits{MaxAttempts: 2}})
	if err == nil {
		t.Fatal("始终非法时应返回错误")
	}
	if len(vs) == 0 || len(rt.requests) != 2 {
		t.Fatalf("应尝试 2 次并返回 violations: requests=%d vs=%d", len(rt.requests), len(vs))
	}
}

func TestResolveTWCProvider(t *testing.T) {
	st := &stack{
		proj: &project.ProjectSpec{TWC: &project.TWCConfig{Planner: "github.com/acme/proj-planner"}},
		ws:   &workspace.Workspace{TWC: &project.TWCConfig{Planner: "github.com/acme/ws-planner"}},
	}
	t.Setenv("TRUSS_TWC_PLANNER", "env-planner")
	if got := st.resolveTWCProvider("explicit/id"); got != "id" {
		t.Fatalf("显式 provider 优先并归一化成短名: %q", got)
	}
	if got := st.resolveTWCProvider(""); got != "proj-planner" {
		t.Fatalf("project 应覆盖 workspace: %q", got)
	}
	st.proj.TWC = nil
	if got := st.resolveTWCProvider(""); got != "ws-planner" {
		t.Fatalf("workspace 应作为默认: %q", got)
	}
	st.ws.TWC = nil
	if got := st.resolveTWCProvider(""); got != "env-planner" {
		t.Fatalf("env 应兜底: %q", got)
	}
	t.Setenv("TRUSS_TWC_PLANNER", "")
	if got := st.resolveTWCProvider(""); got != "" {
		t.Fatalf("全空应返回空: %q", got)
	}
}

func TestPlanTWCRejectsMissingPlugin(t *testing.T) {
	rt := &plannerRuntime{responses: []json.RawMessage{
		plannerResponse(t,
			`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/ghost":{"version":"1.0.0"}}}`,
			`{"schemaVersion":"twc/v1","nodes":[{"id":"x","plugin":"github.com/timeooout/ghost","tool":"T"}]}`),
	}}
	st := plannerStack(t, rt)
	_, vs, err := st.planTWC(context.Background(), "planner", planner.Request{Intent: "x", Limits: planner.Limits{MaxAttempts: 1}})
	if err == nil {
		t.Fatal("引用未安装插件应激活检查失败")
	}
	found := false
	for _, v := range vs {
		if v.RuleID == "P-018" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应返回 P-018 诊断: %v", vs)
	}
}
