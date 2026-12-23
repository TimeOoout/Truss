package httpapi

import (
	"net/http"
	"testing"
)

// 这些用例锁定输入契约的边界，防止再次出现「200 但什么都没有」或 500。

const twoIdenticalManifests = `{"manifests":[
  {"apiVersion":"truss/v1","declared":{
    "name":"a","version":"1.0.0","mode":"wasm","sdk":true,
    "runtime":{"entry":"plugin.wasm"}}},
  {"apiVersion":"truss/v1","declared":{
    "name":"a","version":"1.0.0","mode":"wasm","sdk":true,
    "runtime":{"entry":"plugin.wasm"}}}
]}`

// TestCheckEndpointDuplicate 验证重复清单给出可读诊断，而不是空 violations。
func TestCheckEndpointDuplicate(t *testing.T) {
	code, resp := postCheck(t, twoIdenticalManifests)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if resp.OK {
		t.Fatal("重复清单不应判为 OK")
	}
	if len(resp.Violations) == 0 {
		t.Fatal("重复清单必须给出至少一条诊断")
	}
	if resp.Violations[0].RuleID != "M-016" {
		t.Fatalf("期望 M-016，实际 %s", resp.Violations[0].RuleID)
	}
}

// TestCheckEndpointNullManifest 验证 null 元素不会 panic 成 500。
//
// 这里刻意选择「200 + 结构化诊断」而不是 400：null 和重复一样，
// 都是「输入有问题但可以告诉调用方怎么改」，走同一套诊断比两套状态码更好用。
func TestCheckEndpointNullManifest(t *testing.T) {
	code, resp := postCheck(t, `{"manifests":[null]}`)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200（不应 panic 成 500）", code)
	}
	if len(resp.Violations) == 0 {
		t.Fatal("null 清单必须给出诊断")
	}
	if resp.Violations[0].RuleID != "M-016" {
		t.Fatalf("期望 M-016，实际 %s", resp.Violations[0].RuleID)
	}
}

// TestRepairEndpointUnlimitedBudget 验证省略 budget 时可行性与实际修复一致。
func TestRepairEndpointUnlimitedBudget(t *testing.T) {
	code, resp := postRepair(t, phantomBody(""))
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if !resp.Feasible {
		t.Fatalf("省略 budget 应表示不限预算，实际 total=%d budget=%d unresolved=%v",
			resp.Plan.Total, resp.Plan.Budget, resp.Plan.Unresolved)
	}
	if resp.Plan.Total == 0 {
		t.Fatal("应产生非空修复计划")
	}
}

// TestRepairEndpointCarriesUnverified 验证 /v1/repair 不再丢掉 unverified。
//
// 这些清单都没有 observed 段，所以 G-004/5/6 根本没执行；
// 必须如实标注，不能让调用方以为「afterViolations 为空 = 全都查过了」。
func TestRepairEndpointCarriesUnverified(t *testing.T) {
	_, resp := postRepair(t, phantomBody(""))
	if !resp.Unverified {
		t.Fatal("缺少 observed 段时应返回 unverified:true")
	}
	if resp.Status != "structural_only" {
		t.Fatalf("status 应为 structural_only，实际 %q", resp.Status)
	}
}
