// 本文件（dsh_project_test.go）：DSH 显式路由配置的解析、发现与覆盖规则测试。
//
// truss: v2.7.7-alpha

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDSHTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverDSHProjectRouteFromProjectConfig(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(project, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", "truss.exe")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDSHTestJSON(t, filepath.Join(project, "truss.project", "hook.json"), map[string]any{
		"schema":   dshHookProjectSchema,
		"trussExe": "../bin/truss.exe",
		"dataDir":  ".truss",
		"mcp":      map[string]any{"enabled": true, "allowWrite": false},
	})
	sub := filepath.Join(project, "sub", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	route, err := discoverDSHProjectRoute(sub)
	if err != nil || route == nil {
		t.Fatalf("route=%+v err=%v", route, err)
	}
	if route.Source != "project-config" || route.ProjectDir != project || route.BaseDir != project {
		t.Fatalf("unexpected route: %+v", route)
	}
	if route.TrussExe != exe || route.DataDir != filepath.Join(project, ".truss") {
		t.Fatalf("relative paths did not resolve against project root: %+v", route)
	}
	if !route.MCPEnabled || route.MCPAllowWrite {
		t.Fatalf("mcp overrides not applied: %+v", route)
	}
}

func TestDiscoverDSHProjectRouteWorkspaceMappingAndPrecedence(t *testing.T) {
	t.Run("workspace mapping", func(t *testing.T) {
		workspace := t.TempDir()
		project := filepath.Join(workspace, "lienis-assistant")
		if err := os.MkdirAll(filepath.Join(project, "truss.project"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workspace, "truss.exe"), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeDSHTestJSON(t, filepath.Join(workspace, ".truss", "hook.json"), map[string]any{
			"schema":     dshHookProjectSchema,
			"trussExe":   "truss.exe",
			"projectDir": "lienis-assistant",
			"dataDir":    ".truss",
		})
		route, err := discoverDSHProjectRoute(workspace)
		if err != nil || route == nil {
			t.Fatalf("route=%+v err=%v", route, err)
		}
		if route.Source != "project-config" || route.BaseDir != workspace || route.ProjectDir != project {
			t.Fatalf("unexpected workspace route: %+v", route)
		}
		if route.TrussExe != filepath.Join(workspace, "truss.exe") || route.DataDir != filepath.Join(workspace, ".truss") {
			t.Fatalf("workspace-relative paths resolve against workspace root: %+v", route)
		}
		if !route.MCPEnabled || !route.MCPAllowWrite {
			t.Fatalf("mcp defaults should enable router and write tools: %+v", route)
		}
	})

	t.Run("project config wins over workspace config", func(t *testing.T) {
		workspace := t.TempDir()
		if err := os.MkdirAll(filepath.Join(workspace, "truss.project"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeDSHTestJSON(t, filepath.Join(workspace, "truss.project", "hook.json"), map[string]any{
			"schema":  dshHookProjectSchema,
			"dataDir": "project-data",
		})
		writeDSHTestJSON(t, filepath.Join(workspace, ".truss", "hook.json"), map[string]any{
			"schema":  dshHookProjectSchema,
			"dataDir": "workspace-data",
		})
		route, err := discoverDSHProjectRoute(workspace)
		if err != nil || route == nil {
			t.Fatalf("route=%+v err=%v", route, err)
		}
		if route.DataDir != filepath.Join(workspace, "project-data") || route.ProjectDir != workspace {
			t.Fatalf("project hook.json should take precedence: %+v", route)
		}
	})
}

func TestDSHProjectConfigValidation(t *testing.T) {
	cases := []struct {
		name     string
		content  string
		dotTruss bool
	}{
		{name: "bad json", content: `{"schema":`},
		{name: "unknown top field", content: `{"schema":"truss.hook-project/v1","dataDir":".truss","extra":1}`},
		{name: "wrong schema", content: `{"schema":"truss.hook-project/v2","dataDir":".truss"}`},
		{name: "missing dataDir", content: `{"schema":"truss.hook-project/v1"}`},
		{name: "unknown mcp field", content: `{"schema":"truss.hook-project/v1","dataDir":".truss","mcp":{"enabled":true,"extra":1}}`},
		{name: "non-bool mcp", content: `{"schema":"truss.hook-project/v1","dataDir":".truss","mcp":{"enabled":"yes"}}`},
		{name: "trailing json", content: `{"schema":"truss.hook-project/v1","dataDir":".truss"} {}`},
		{name: "dot truss without projectDir", content: `{"schema":"truss.hook-project/v1","dataDir":".truss"}`, dotTruss: true},
		{name: "missing project", content: `{"schema":"truss.hook-project/v1","dataDir":".truss","projectDir":"nope"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if !tc.dotTruss {
				if err := os.MkdirAll(filepath.Join(dir, "truss.project"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "truss.project", "hook.json"), []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(filepath.Join(dir, ".truss"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, ".truss", "hook.json"), []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if route, err := discoverDSHProjectRoute(dir); err == nil {
				t.Fatalf("expected validation error, got route=%+v", route)
			}
		})
	}
}

func TestDiscoverDSHProjectRouteAbsentReturnsNil(t *testing.T) {
	dir := t.TempDir()
	route, err := discoverDSHProjectRoute(dir)
	if err != nil || route != nil {
		t.Fatalf("absent config should return nil,nil; route=%+v err=%v", route, err)
	}
}

func TestDSHProjectConfigErrorIncludesUnknownField(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "truss.project", "hook.json")
	if err := os.WriteFile(path, []byte(`{"schema":"truss.hook-project/v1","dataDir":".truss","typo":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := discoverDSHProjectRoute(dir)
	if err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatalf("error should name unknown field: %v", err)
	}
}
