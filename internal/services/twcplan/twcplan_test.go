// 本文件（twcplan_test.go）：twcplan 的 fake caller 重试/反馈/激活校验与 provider 解析独立测试。
//
// truss: v2.5.8-alpha

package twcplan

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/twc/planner"
)

type fakePlannerCall struct {
	responses []json.RawMessage
	requests  []planner.Request
}

func (f *fakePlannerCall) call(_ context.Context, provider string, raw []byte) ([]byte, error) {
	var req planner.Request
	_ = json.Unmarshal(raw, &req)
	f.requests = append(f.requests, req)
	i := len(f.requests) - 1
	if i >= len(f.responses) {
		i = len(f.responses) - 1
	}
	return f.responses[i], nil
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
	fake := &fakePlannerCall{responses: []json.RawMessage{
		plannerResponse(t, `{"schemaVersion":"bad"}`, `{}`),
		plannerResponse(t, `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`,
			`{"schemaVersion":"twc/v1","nodes":[{"id":"c","builtin":"project-check"}]}`),
	}}
	resp, vs, err := (&Service{Call: fake.call}).Plan(context.Background(), "planner", planner.Request{Intent: "新建项目", Limits: planner.Limits{MaxAttempts: 2}})
	if err != nil {
		t.Fatalf("重试后应通过: %v (%v)", err, vs)
	}
	if len(fake.requests) != 2 || len(fake.requests[0].Violations) != 0 || len(fake.requests[1].Violations) == 0 {
		t.Fatalf("第一次失败后应把 violations 反馈给第二次请求: %+v", fake.requests)
	}
	if len(resp.Candidate.Project) == 0 {
		t.Fatal("应返回 planner 的候选")
	}
}

func TestPlanTWCExhaustsAttempts(t *testing.T) {
	fake := &fakePlannerCall{responses: []json.RawMessage{
		plannerResponse(t, `{"schemaVersion":"bad"}`, `{}`),
	}}
	_, vs, err := (&Service{Call: fake.call}).Plan(context.Background(), "planner", planner.Request{Intent: "x", Limits: planner.Limits{MaxAttempts: 2}})
	if err == nil {
		t.Fatal("始终非法时应返回错误")
	}
	if len(vs) == 0 || len(fake.requests) != 2 {
		t.Fatalf("应尝试 2 次并返回 violations: requests=%d vs=%d", len(fake.requests), len(vs))
	}
}

func TestResolveTWCProvider(t *testing.T) {
	t.Setenv("TRUSS_TWC_PLANNER", "env-planner")
	if got := ResolveProvider("explicit/id", "github.com/acme/proj-planner"); got != "id" {
		t.Fatalf("显式 provider 优先并归一化成短名: %q", got)
	}
	if got := ResolveProvider("", "github.com/acme/proj-planner"); got != "proj-planner" {
		t.Fatalf("project provider 应生效: %q", got)
	}
	if got := ResolveProvider("", ""); got != "env-planner" {
		t.Fatalf("env 应兜底: %q", got)
	}
	t.Setenv("TRUSS_TWC_PLANNER", "")
	if got := ResolveProvider("", ""); got != "" {
		t.Fatalf("全空应返回空: %q", got)
	}
}

func TestPlanTWCRejectsMissingPlugin(t *testing.T) {
	fake := &fakePlannerCall{responses: []json.RawMessage{
		plannerResponse(t,
			`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/ghost":{"version":"1.0.0"}}}`,
			`{"schemaVersion":"twc/v1","nodes":[{"id":"x","plugin":"github.com/timeooout/ghost","tool":"T"}]}`),
	}}
	_, vs, err := (&Service{Call: fake.call}).Plan(context.Background(), "planner", planner.Request{Intent: "x", Limits: planner.Limits{MaxAttempts: 1}})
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

func TestPlanTWCWithoutCallerReturnsSchedulerNotReady(t *testing.T) {
	_, _, err := (&Service{}).Plan(context.Background(), "planner", planner.Request{Intent: "x"})
	if !errors.Is(err, ErrSchedulerNotReady) {
		t.Fatalf("nil Call should preserve ErrSchedulerNotReady, got %v", err)
	}
}
