// 本文件（plugin_calls_test.go）：0096 /api/calls 只能查询已注册且可用项目实例的回归测试。
//
// truss: v2.7.0-alpha

package app

import (
	"testing"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

func TestListPluginUICallsRejectsUnknownProjectInstance(t *testing.T) {
	data := t.TempDir()
	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:1", nil)
	st.dataDir = data
	if _, err := st.listPluginUICalls("any-plugin", "project:not-registered"); err == nil {
		t.Fatal("unknown/unregistered project instance must be rejected")
	}
	if _, err := st.listPluginUICalls("any-plugin", "standalone"); err != nil {
		t.Fatalf("standalone query should stay allowed: %v", err)
	}
}
