package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// postRepair 发一个 POST /v1/repair 请求。
func postRepair(t *testing.T, body string) (int, repairResponse) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/v1/repair", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	NewRouter("test", WithInsecureNoAuth()).ServeHTTP(w, req)

	var resp repairResponse
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("响应不是合法 JSON: %v\n%s", err, w.Body.String())
		}
	}
	return w.Code, resp
}

// phantomBody 是一份带幻影依赖的清单（依赖 ghost，预算可调）。
func phantomBody(budget string) string {
	b := ""
	if budget != "" {
		b = `,"budget":` + budget
	}
	return `{"manifests":[{
      "apiVersion":"truss/v1",
      "declared":{
        "name":"a","version":"1.0.0","mode":"wasm","sdk":true,
        "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
        "runtime":{"entry":"plugin.wasm"}
      }
    }]` + b + `}`
}

// TestRepairEndpointFixesPhantom 验证端到端修复：删边后的清单能被 Gate 接受。
func TestRepairEndpointFixesPhantom(t *testing.T) {
	code, resp := postRepair(t, phantomBody("10"))
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if !resp.Feasible {
		t.Fatalf("预算充足时应可行，实际 total=%d budget=%d unresolved=%v",
			resp.Plan.Total, resp.Plan.Budget, resp.Plan.Unresolved)
	}
	if len(resp.Plan.Ops) != 1 {
		t.Fatalf("应产生 1 条操作，实际 %d: %v", len(resp.Plan.Ops), resp.Plan.Ops)
	}
	if resp.Plan.Ops[0].Kind.String() != "drop-hard" {
		t.Fatalf("操作类型应为 drop-hard，实际 %s", resp.Plan.Ops[0].Kind)
	}
	if resp.Plan.Total != 5 {
		t.Fatalf("总代价应为 5，实际 %d", resp.Plan.Total)
	}

	// 修复后的清单必须没有阻塞级违规。
	blocking := 0
	for _, v := range resp.After {
		if v.Severity == manifest.SeverityError {
			blocking++
		}
	}
	if blocking != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", resp.After)
	}

	// 返回的清单应真的把依赖删掉了。
	if len(resp.Fixed) != 1 {
		t.Fatalf("应返回 1 份清单，实际 %d", len(resp.Fixed))
	}
	if n := len(resp.Fixed[0].Declared.Dependencies.Hard); n != 0 {
		t.Fatalf("修复后硬依赖应为 0 条，实际 %d", n)
	}
}

// TestRepairEndpointOverBudget 验证预算不足时如实报告不可行。
func TestRepairEndpointOverBudget(t *testing.T) {
	code, resp := postRepair(t, phantomBody("3")) // 删硬边要 5
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if resp.Feasible {
		t.Fatal("超预算不应判为可行")
	}
	if len(resp.Plan.Ops) != 0 {
		t.Fatalf("超预算时不应执行操作，实际 %v", resp.Plan.Ops)
	}
	if len(resp.Plan.Unresolved) == 0 {
		t.Fatal("应报告未解决的违规")
	}
	if !resp.Plan.BudgetExhausted {
		t.Fatal("超预算停止时应标记 budgetExhausted")
	}
}

// TestRepairEndpointBadRequests 覆盖三类用法错误。
func TestRepairEndpointBadRequests(t *testing.T) {
	cases := map[string]string{
		"坏 JSON": `{"manifests": [` + "oops" + `]}`,
		"缺字段":    `{"budget":10}`,
		"负预算":    `{"manifests":[],"budget":-1}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			code, _ := postRepair(t, body)
			if code != http.StatusBadRequest {
				t.Fatalf("状态码 = %d, 期望 400", code)
			}
		})
	}
}

// TestRepairEndpointEmptySet 验证空集合是合法输入（没有任何违规可修）。
func TestRepairEndpointEmptySet(t *testing.T) {
	code, resp := postRepair(t, `{"manifests":[]}`)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if !resp.Feasible || len(resp.Plan.Ops) != 0 {
		t.Fatalf("空集合应返回空且可行的计划: %+v", resp.Plan)
	}
}
