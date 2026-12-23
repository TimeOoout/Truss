// 本文件（pluginruntime_test.go）：Host 插件 token/scheduler/capability host 构建独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

func TestNewPluginTokensDeduplicatesNames(t *testing.T) {
	manifests := []*manifest.Manifest{
		{Declared: manifest.Declared{Name: "a", Version: "1"}},
		{Declared: manifest.Declared{Name: "b", Version: "1"}},
		{Declared: manifest.Declared{Name: "a", Version: "2"}},
	}
	got, err := NewPluginTokens(manifests)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tokens) != 2 || len(got.CTL) != 2 || got.Tokens["a"] == "" || got.Tokens["b"] == "" || got.Tokens["a"] == got.Tokens["b"] {
		t.Fatalf("plugin token set wrong: %#v", got)
	}
	if got.CTL[got.Tokens["a"]] != "a" || got.CTL[got.Tokens["b"]] != "b" {
		t.Fatalf("token reverse index wrong: %#v", got.CTL)
	}
}

func TestNewCapabilityHostDataRootMissing(t *testing.T) {
	h := NewCapabilityHost(nil, nil, nil, map[string]string{}, t.TempDir())
	if h == nil {
		t.Fatal("capability host should be constructed")
	}
}

func TestNewPluginScheduler(t *testing.T) {
	s, err := NewPluginScheduler(nil, func(*manifest.Manifest) (runtime.Runtime, error) { return nil, nil }, 0)
	if err != nil || s == nil {
		t.Fatalf("scheduler construction failed: %v", err)
	}
}

func TestPluginRuntimeFactoryRequiresToken(t *testing.T) {
	factory := NewPluginRuntimeFactory(PluginFactoryDeps{Tokens: map[string]string{}}, nil, nil)
	m := &manifest.Manifest{Declared: manifest.Declared{Name: "x", Version: "1"}}
	if _, err := factory(m); err == nil || !strings.Contains(err.Error(), "缺少已分配令牌") {
		t.Fatalf("missing token error = %v", err)
	}
}
