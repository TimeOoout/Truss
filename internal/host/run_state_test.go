// 本文件（run_state_test.go）：Host RunState 活动 scope 与 root 汇总计数独立测试。
//
// truss: v2.5.8-alpha

package host

import "testing"

func TestRunStateScopesAndRootSummaries(t *testing.T) {
	r := NewRunState()
	if r.HasActiveRuns() || r.ActiveRunIDForProject("/p/a") != "" {
		t.Fatal("new run state should be empty")
	}
	r.Register("r1", "/p/a", "/run1", nil, "")
	r.Register("r2", "/p/b", "/run2", nil, "")
	if !r.HasActiveRuns() || r.ActiveRunIDForProject("/p/a") != "r1" || r.ActiveRunIDForProject("/p/b") != "r2" {
		t.Fatal("active scopes wrong")
	}
	scope := r.Unregister("r2", nil, "")
	if scope.ProjectRoot != "/p/b" || scope.RunDir != "/run2" || r.HasActiveRuns() != true || r.ActiveRunIDForProject("/p/b") != "" {
		t.Fatalf("unregister scope wrong: %+v", scope)
	}
	r.AddRootRun("r1", "/p/a")
	r.AddRootRun("r2", "/p/a")
	r.AddRootRun("r3", "/p/b")
	if !r.HasActiveProject("/p/a") || !r.HasActiveProject("/p/b") || r.HasActiveProject("/p/c") {
		t.Fatal("project counts wrong")
	}
	ids := r.PreserveIDs()
	if len(ids) != 3 || !ids["r1"] || !ids["r2"] || !ids["r3"] {
		t.Fatalf("preserve IDs wrong: %v", ids)
	}
	ids["r1"] = false
	r.RemoveRootRun("r1", "/p/a")
	if !r.HasActiveProject("/p/a") || r.PreserveIDs()["r1"] {
		t.Fatal("remove one of two project runs should keep project active")
	}
	r.RemoveRootRun("r2", "/p/a")
	r.RemoveRootRun("r3", "/p/b")
	if r.HasActiveProject("/p/a") || r.HasActiveProject("/p/b") || len(r.PreserveIDs()) != 0 {
		t.Fatal("remove should clear counts/IDs")
	}
}
