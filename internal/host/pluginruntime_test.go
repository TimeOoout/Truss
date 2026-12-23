// 本文件（pluginruntime_test.go）：Host 插件 token/scheduler/capability host 构建独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/twc/project"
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

func TestNewCapabilityHostUsesProjectPermissionsAndNoWorkspaceRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{Declared: manifest.Declared{
		Name: "a", Version: "1.0.0",
		Capabilities: manifest.Capabilities{Requires: []string{"fs.read", "workspace.read"}},
	}}
	allowed := NewCapabilityHost([]*manifest.Manifest{m}, &project.ProjectSpec{Permissions: []string{"fs.read", "workspace.read"}}, nil, map[string]string{"a": dir}, t.TempDir())
	if got, err := allowed.Read("a", "x.txt"); err != nil || string(got) != "ok" {
		t.Fatalf("project permission fs.read should allow plugin read: %q err=%v", got, err)
	}
	// workspace 已按 0082 解绑：即使声明且被项目 permissions 允许，也没有 workspace 根。
	if _, err := allowed.Read("a", "workspace:x.txt"); err == nil {
		t.Fatal("production capability host must leave workspace root unconfigured")
	}
	denied := NewCapabilityHost([]*manifest.Manifest{m}, &project.ProjectSpec{Permissions: []string{}}, nil, map[string]string{"a": dir}, t.TempDir())
	if _, err := denied.Read("a", "x.txt"); !errors.Is(err, capability.ErrDenied) {
		t.Fatalf("explicit empty project permissions should deny all: %v", err)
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
