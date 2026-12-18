// 本文件（planner_test.go）：TWC planner 契约 JSON 往返测试。
//
// truss: v2.0.0-alpha
package planner

import (
	"encoding/json"
	"testing"
)

func TestContractRoundTrip(t *testing.T) {
	req := Request{Intent: "加一个背单词插件", Plugins: []PluginSummary{{ID: "reader", Version: "1.0.0"}}, Limits: Limits{MaxAttempts: 3}}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var back Request
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Intent != req.Intent || len(back.Plugins) != 1 || back.Limits.MaxAttempts != 3 {
		t.Fatalf("Request 往返不一致: %+v", back)
	}
	resp := Response{Candidate: Candidate{
		Project:  json.RawMessage(`{"schemaVersion":"twc/v1"}`),
		Workflow: json.RawMessage(`{"schemaVersion":"twc/v1","nodes":[]}`),
	}}
	raw, err = json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var back2 Response
	if err := json.Unmarshal(raw, &back2); err != nil {
		t.Fatal(err)
	}
	if len(back2.Candidate.Project) == 0 || len(back2.Candidate.Workflow) == 0 {
		t.Fatalf("Candidate 往返不一致: %+v", back2)
	}
	if ToolName != "TwcPlan" {
		t.Fatal("ToolName 变了")
	}
}
