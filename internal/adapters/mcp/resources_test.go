package mcp

import "testing"

func TestMCPResourcesListAndRead(t *testing.T) {
	raw, _ := resourcesRead([]byte(`{"uri":"truss://schema/twc"}`))
	if raw == nil {
		t.Fatal("resources/read schema 返回 nil")
	}
	if _, err := resourcesRead([]byte(`{"uri":"truss://rule/P-026"}`)); err != nil {
		t.Fatalf("resources/read rule: %v", err)
	}
	if _, err := resourcesRead([]byte(`{"uri":"truss://nope"}`)); err == nil {
		t.Fatal("未知 resource 应返回错误")
	}
}
