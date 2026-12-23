// 本文件（capability_e2e_test.go）：SDK→httpapi→Host 逻辑根 E2E（CR-097）。
//
// truss: v2.0.3-beta.1
package sdk

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

func TestReadWriteLogicalRootsThroughHTTP(t *testing.T) {
	wsRoot, projRoot, runRoot, pluginRoot := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	ms := []*manifest.Manifest{
		{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{Name: "p", Version: "1.0.0", Capabilities: manifest.Capabilities{Requires: []string{
			"fs.read", "fs.write", "workspace.read", "workspace.write", "project.read", "project.write", "run.read", "run.write",
		}}}},
		{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{Name: "no-ws", Version: "1.0.0", Capabilities: manifest.Capabilities{Requires: []string{"fs.read"}}}},
	}
	capHost := capability.NewHost(capability.NewPolicy(ms), func(string) (string, error) { return pluginRoot, nil },
		capability.WithWorkspaceRoot(wsRoot), capability.WithProjectRoot(projRoot), capability.WithRunRoot(runRoot))
	router := httpapi.NewRouter("test", httpapi.WithCapability(httpapi.CapabilityDeps{
		Host: capHost, Plugins: map[string]string{"tok": "p", "no-tok": "no-ws"},
	}))
	srv := httptest.NewServer(router)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	ctx := withHost(context.Background(), &host{name: "p", addr: addr, token: "tok"})

	for _, tc := range []struct{ root, file string }{
		{"workspace", filepath.Join(wsRoot, "x.txt")},
		{"project", filepath.Join(projRoot, "x.txt")},
		{"run", filepath.Join(runRoot, "x.txt")},
	} {
		if err := WriteFile(ctx, tc.root+":x.txt", []byte("hi-"+tc.root)); err != nil {
			t.Fatalf("SDK WriteFile(%s:): %v", tc.root, err)
		}
		got, err := ReadFile(ctx, tc.root+":x.txt")
		if err != nil || string(got) != "hi-"+tc.root {
			t.Fatalf("SDK ReadFile(%s:): %q %v", tc.root, got, err)
		}
		if b, err := os.ReadFile(tc.file); err != nil || string(b) != "hi-"+tc.root {
			t.Fatalf("%s: 文件落点不对: %q %v", tc.root, b, err)
		}
	}
	// 未声明 workspace.read 的插件被拒绝
	noCtx := withHost(context.Background(), &host{name: "no-ws", addr: addr, token: "no-tok"})
	if _, err := ReadFile(noCtx, "workspace:x.txt"); err == nil {
		t.Fatal("未声明 workspace.read 时 SDK ReadFile(workspace:) 应报错")
	}
}
